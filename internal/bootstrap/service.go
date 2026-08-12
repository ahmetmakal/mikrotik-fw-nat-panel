package bootstrap

import (
	"fmt"
	"strings"

	"github.com/ahmetmakal/mikrotik-fw-nat-panel/internal/mikrotik"
	"github.com/ahmetmakal/mikrotik-fw-nat-panel/internal/nat"
	"github.com/ahmetmakal/mikrotik-fw-nat-panel/internal/store"
)

type PlannedRule struct {
	Kind    string         `json:"kind"` // address-list | filter | nat
	Comment string         `json:"comment"`
	Summary string         `json:"summary"`
	Fields  map[string]any `json:"fields"`
}

type Status struct {
	Reachable      bool          `json:"reachable"`
	Identity       string        `json:"identity,omitempty"`
	Version        string        `json:"version,omitempty"`
	Configured     bool          `json:"configured"`
	NeedsBootstrap bool          `json:"needsBootstrap"`
	Missing        []string      `json:"missing,omitempty"`
	Error          string        `json:"error,omitempty"`
	Masquerade     bool          `json:"masquerade"`
	MgmtList       bool          `json:"mgmtList"`
	MgmtAccept     bool          `json:"mgmtAccept"`
	MgmtDrop       bool          `json:"mgmtDrop"`
	HostCount      int           `json:"hostCount"`
	UnmanagedCount int           `json:"unmanagedCount"`
	Planned        []PlannedRule `json:"planned,omitempty"`
}

type Service struct{}

func New() *Service { return &Service{} }

func (s *Service) Assess(client *mikrotik.Client, router store.Router) Status {
	st := Status{}
	id, err := client.Identity()
	if err != nil {
		st.Reachable = false
		st.Error = err.Error()
		st.NeedsBootstrap = true
		return st
	}
	st.Reachable = true
	st.Identity = id.Name
	if res, err := client.Resource(); err == nil {
		st.Version = res.Version
	}

	natRules, err := client.ListNAT()
	if err != nil {
		st.Error = err.Error()
		return st
	}
	filters, err := client.ListFilter()
	if err != nil {
		st.Error = err.Error()
		return st
	}
	lists, err := client.ListAddressList()
	if err != nil {
		st.Error = err.Error()
		return st
	}

	inv := nat.Aggregate(natRules)
	st.Masquerade = inv.Masquerade || hasMasquerade(natRules, router.WANInterface)
	st.HostCount = len(inv.Hosts)
	st.UnmanagedCount = len(inv.Unmanaged)
	st.MgmtList = hasMgmtList(lists, router.MgmtCIDR)
	st.MgmtAccept = hasMgmtAccept(filters)
	st.MgmtDrop = hasMgmtDrop(filters)

	var missing []string
	if !st.MgmtList && router.MgmtCIDR != "" {
		missing = append(missing, "MGMT address-list")
	}
	if !st.MgmtAccept {
		missing = append(missing, "MGMT accept filter")
	}
	if !st.MgmtDrop {
		missing = append(missing, "MGMT drop filter")
	}
	if !st.Masquerade {
		missing = append(missing, "WAN masquerade")
	}
	st.Missing = missing
	st.Configured = len(missing) == 0
	st.NeedsBootstrap = !st.Configured
	st.Planned = s.plan(router, st)
	return st
}

func (s *Service) Plan(client *mikrotik.Client, router store.Router) (Status, error) {
	st := s.Assess(client, router)
	if !st.Reachable {
		return st, fmt.Errorf("router unreachable: %s", st.Error)
	}
	return st, nil
}

func (s *Service) Apply(client *mikrotik.Client, router store.Router, disableTelnet bool) (Status, error) {
	st := s.Assess(client, router)
	if !st.Reachable {
		return st, fmt.Errorf("router unreachable: %s", st.Error)
	}
	for _, p := range st.Planned {
		switch p.Kind {
		case "address-list":
			if _, err := client.AddAddressList(p.Fields); err != nil {
				return st, fmt.Errorf("address-list: %w", err)
			}
		case "filter":
			if _, err := client.AddFilter(p.Fields); err != nil {
				return st, fmt.Errorf("filter: %w", err)
			}
		case "nat":
			if _, err := client.AddNAT(p.Fields); err != nil {
				return st, fmt.Errorf("nat: %w", err)
			}
		}
	}
	if disableTelnet {
		_ = client.DisableTelnet()
	}
	return s.Assess(client, router), nil
}

func (s *Service) plan(router store.Router, st Status) []PlannedRule {
	var out []PlannedRule
	prefix := nat.BaselineCommentPrefix

	if !st.MgmtList && router.MgmtCIDR != "" {
		comment := prefix + " MGMT list"
		out = append(out, PlannedRule{
			Kind:    "address-list",
			Comment: comment,
			Summary: fmt.Sprintf("address-list MGMT %s", router.MgmtCIDR),
			Fields: map[string]any{
				"list":    "MGMT",
				"address": router.MgmtCIDR,
				"comment": comment,
			},
		})
	}
	if !st.MgmtAccept {
		comment := prefix + " Allow MGMT access"
		out = append(out, PlannedRule{
			Kind:    "filter",
			Comment: comment,
			Summary: "input accept TCP 22,23,8291 from MGMT",
			Fields: map[string]any{
				"chain":            "input",
				"action":           "accept",
				"protocol":         "tcp",
				"dst-port":         "22,23,8291",
				"src-address-list": "MGMT",
				"comment":          comment,
			},
		})
	}
	if !st.MgmtDrop {
		comment := prefix + " Drop mgmt from Internet"
		out = append(out, PlannedRule{
			Kind:    "filter",
			Comment: comment,
			Summary: "input drop TCP 22,23,8291",
			Fields: map[string]any{
				"chain":    "input",
				"action":   "drop",
				"protocol": "tcp",
				"dst-port": "22,23,8291",
				"comment":  comment,
			},
		})
	}
	if !st.Masquerade {
		comment := prefix + " masquerade"
		iface := router.WANInterface
		if iface == "" {
			iface = "ether1"
		}
		out = append(out, PlannedRule{
			Kind:    "nat",
			Comment: comment,
			Summary: fmt.Sprintf("srcnat masquerade out=%s", iface),
			Fields: map[string]any{
				"chain":         "srcnat",
				"action":        "masquerade",
				"out-interface": iface,
				"comment":       comment,
			},
		})
	}
	return out
}

func hasMasquerade(rules []mikrotik.NatRule, wanIF string) bool {
	for _, r := range rules {
		if strings.ToLower(mikrotik.Str(r, "chain")) != "srcnat" {
			continue
		}
		if strings.ToLower(mikrotik.Str(r, "action")) != "masquerade" {
			continue
		}
		out := mikrotik.Str(r, "out-interface")
		if wanIF == "" || out == "" || out == wanIF {
			return true
		}
	}
	return false
}

func hasMgmtList(entries []mikrotik.AddressListEntry, cidr string) bool {
	for _, e := range entries {
		if mikrotik.Str(e, "list") != "MGMT" {
			continue
		}
		if cidr == "" || mikrotik.Str(e, "address") == cidr {
			return true
		}
		// Any MGMT entry counts as present if CIDR empty or different entry exists
		if cidr != "" {
			continue
		}
		return true
	}
	// If MGMT list has any entry, consider present when checking bootstrap for existing routers
	for _, e := range entries {
		if mikrotik.Str(e, "list") == "MGMT" {
			return true
		}
	}
	return false
}

func hasMgmtAccept(filters []mikrotik.FilterRule) bool {
	for _, f := range filters {
		if strings.ToLower(mikrotik.Str(f, "chain")) != "input" {
			continue
		}
		if strings.ToLower(mikrotik.Str(f, "action")) != "accept" {
			continue
		}
		if mikrotik.Str(f, "src-address-list") != "MGMT" {
			continue
		}
		ports := mikrotik.Str(f, "dst-port")
		if strings.Contains(ports, "22") && strings.Contains(ports, "8291") {
			return true
		}
		comment := mikrotik.Str(f, "comment")
		if strings.Contains(comment, "MGMT") || strings.HasPrefix(comment, nat.BaselineCommentPrefix) {
			return true
		}
	}
	return false
}

func hasMgmtDrop(filters []mikrotik.FilterRule) bool {
	for _, f := range filters {
		if strings.ToLower(mikrotik.Str(f, "chain")) != "input" {
			continue
		}
		if strings.ToLower(mikrotik.Str(f, "action")) != "drop" {
			continue
		}
		ports := mikrotik.Str(f, "dst-port")
		if strings.Contains(ports, "22") && strings.Contains(ports, "8291") {
			// Prefer rules without src-address-list (internet drop)
			if mikrotik.Str(f, "src-address-list") == "" {
				return true
			}
		}
		comment := mikrotik.Str(f, "comment")
		if strings.Contains(strings.ToLower(comment), "drop") && strings.Contains(comment, "Winbox") {
			return true
		}
		if strings.HasPrefix(comment, nat.BaselineCommentPrefix) && strings.Contains(strings.ToLower(comment), "drop") {
			return true
		}
	}
	return false
}
