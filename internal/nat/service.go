package nat

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ahmetmakal/mikrotik-fw-nat-panel/internal/mikrotik"
)

const BaselineCommentPrefix = "panel-baseline:"

type Mapping struct {
	Service     string `json:"service"`
	PublicPort  int    `json:"publicPort"`
	PrivatePort int    `json:"privatePort"`
	Protocol    string `json:"protocol"`
	RuleID      string `json:"ruleId"`
	Comment     string `json:"comment"`
	Disabled    bool   `json:"disabled"`
}

type Host struct {
	Name      string    `json:"name"`
	PrivateIP string    `json:"privateIp"`
	Mappings  []Mapping `json:"mappings"`
}

type UnmanagedRule struct {
	ID      string `json:"id"`
	Comment string `json:"comment"`
	Summary string `json:"summary"`
}

type Inventory struct {
	Hosts      []Host          `json:"hosts"`
	Unmanaged  []UnmanagedRule `json:"unmanaged"`
	Masquerade bool            `json:"masquerade"`
}

type CreateHostRequest struct {
	Name      string           `json:"name"`
	PrivateIP string           `json:"privateIp"`
	Mappings  []MappingRequest `json:"mappings"`
}

type MappingRequest struct {
	Service     string `json:"service"`
	PublicPort  int    `json:"publicPort"`
	PrivatePort int    `json:"privatePort"`
	Protocol    string `json:"protocol"`
}

type Service struct {
	client *mikrotik.Client
	wanIP  string
}

func NewService(client *mikrotik.Client, wanIP string) *Service {
	return &Service{client: client, wanIP: wanIP}
}

func (s *Service) Inventory() (Inventory, error) {
	rules, err := s.client.ListNAT()
	if err != nil {
		return Inventory{}, err
	}
	return Aggregate(rules), nil
}

func Aggregate(rules []mikrotik.NatRule) Inventory {
	byHost := map[string]*Host{}
	var hostOrder []string
	var unmanaged []UnmanagedRule
	masquerade := false

	for _, r := range rules {
		chain := strings.ToLower(mikrotik.Str(r, "chain"))
		action := strings.ToLower(mikrotik.Str(r, "action"))
		comment := mikrotik.Str(r, "comment")
		id := mikrotik.Str(r, ".id")
		if id == "" {
			id = mikrotik.Str(r, "id")
		}

		if chain == "srcnat" && action == "masquerade" {
			masquerade = true
			continue
		}
		if chain != "dstnat" {
			continue
		}
		if strings.HasPrefix(comment, BaselineCommentPrefix) {
			continue
		}

		hostName, service, ok := ParseComment(comment)
		if !ok {
			unmanaged = append(unmanaged, UnmanagedRule{
				ID:      id,
				Comment: comment,
				Summary: summarizeRule(r),
			})
			continue
		}

		h := byHost[hostName]
		if h == nil {
			h = &Host{Name: hostName, PrivateIP: mikrotik.Str(r, "to-addresses"), Mappings: []Mapping{}}
			byHost[hostName] = h
			hostOrder = append(hostOrder, hostName)
		}
		if h.PrivateIP == "" {
			h.PrivateIP = mikrotik.Str(r, "to-addresses")
		}
		pub, _ := strconv.Atoi(mikrotik.Str(r, "dst-port"))
		priv, _ := strconv.Atoi(firstPort(mikrotik.Str(r, "to-ports")))
		proto := mikrotik.Str(r, "protocol")
		if proto == "" {
			proto = "tcp"
		}
		h.Mappings = append(h.Mappings, Mapping{
			Service:     service,
			PublicPort:  pub,
			PrivatePort: priv,
			Protocol:    proto,
			RuleID:      id,
			Comment:     comment,
			Disabled:    mikrotik.Str(r, "disabled") == "true",
		})
	}

	hosts := make([]Host, 0, len(hostOrder))
	for _, name := range hostOrder {
		hosts = append(hosts, *byHost[name])
	}
	if unmanaged == nil {
		unmanaged = []UnmanagedRule{}
	}
	return Inventory{Hosts: hosts, Unmanaged: unmanaged, Masquerade: masquerade}
}

func ParseComment(comment string) (host, service string, ok bool) {
	comment = strings.TrimSpace(comment)
	if comment == "" || strings.HasPrefix(comment, BaselineCommentPrefix) {
		return "", "", false
	}
	parts := strings.Fields(comment)
	if len(parts) < 2 {
		return "", "", false
	}
	return parts[0], strings.Join(parts[1:], " "), true
}

func FormatComment(host, service string) string {
	return strings.TrimSpace(host) + " " + strings.TrimSpace(service)
}

func (s *Service) GetHost(name string) (Host, error) {
	inv, err := s.Inventory()
	if err != nil {
		return Host{}, err
	}
	for _, h := range inv.Hosts {
		if h.Name == name {
			return h, nil
		}
	}
	return Host{}, fmt.Errorf("host not found: %s", name)
}

func (s *Service) CreateHost(req CreateHostRequest) (Host, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" || strings.Contains(name, " ") {
		return Host{}, fmt.Errorf("host name required and must not contain spaces")
	}
	if strings.TrimSpace(req.PrivateIP) == "" {
		return Host{}, fmt.Errorf("privateIp required")
	}
	if len(req.Mappings) == 0 {
		return Host{}, fmt.Errorf("at least one mapping required")
	}

	inv, err := s.Inventory()
	if err != nil {
		return Host{}, err
	}
	for _, h := range inv.Hosts {
		if h.Name == name {
			return Host{}, fmt.Errorf("host already exists: %s", name)
		}
	}
	used := usedPublicPorts(inv)
	for _, m := range req.Mappings {
		if err := validateMapping(m, used); err != nil {
			return Host{}, err
		}
		used[m.PublicPort] = true
	}

	for _, m := range req.Mappings {
		proto := strings.ToLower(strings.TrimSpace(m.Protocol))
		if proto == "" {
			proto = "tcp"
		}
		fields := map[string]any{
			"chain":        "dstnat",
			"action":       "dst-nat",
			"protocol":     proto,
			"dst-address":  s.wanIP,
			"dst-port":     strconv.Itoa(m.PublicPort),
			"to-addresses": req.PrivateIP,
			"to-ports":     strconv.Itoa(m.PrivatePort),
			"comment":      FormatComment(name, m.Service),
		}
		if _, err := s.client.AddNAT(fields); err != nil {
			return Host{}, err
		}
	}
	return s.GetHost(name)
}

func (s *Service) DeleteHost(name string) error {
	h, err := s.GetHost(name)
	if err != nil {
		return err
	}
	for _, m := range h.Mappings {
		if err := s.client.DeleteNAT(m.RuleID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) UpdateHost(name, newName, privateIP string) (Host, error) {
	h, err := s.GetHost(name)
	if err != nil {
		return Host{}, err
	}

	renameTo := strings.TrimSpace(newName)
	if renameTo == "" {
		renameTo = name
	}
	if strings.Contains(renameTo, " ") {
		return Host{}, fmt.Errorf("name must not contain spaces")
	}

	ip := strings.TrimSpace(privateIP)
	if ip == "" {
		ip = h.PrivateIP
	}
	if ip == "" {
		return Host{}, fmt.Errorf("privateIp required")
	}

	if renameTo != name {
		inv, err := s.Inventory()
		if err != nil {
			return Host{}, err
		}
		for _, other := range inv.Hosts {
			if other.Name == renameTo {
				return Host{}, fmt.Errorf("name already exists: %s", renameTo)
			}
		}
	}

	for _, m := range h.Mappings {
		fields := map[string]any{}
		if ip != h.PrivateIP {
			fields["to-addresses"] = ip
		}
		if renameTo != name {
			fields["comment"] = FormatComment(renameTo, m.Service)
		}
		if len(fields) == 0 {
			continue
		}
		if err := s.client.PatchNAT(m.RuleID, fields); err != nil {
			return Host{}, err
		}
	}

	// No-op save (same values) still ok
	if renameTo == name && ip == h.PrivateIP {
		return h, nil
	}
	return s.GetHost(renameTo)
}

// UpdateHostIP updates only the private IP; kept for compatibility.
func (s *Service) UpdateHostIP(name, privateIP string) (Host, error) {
	return s.UpdateHost(name, name, privateIP)
}

func (s *Service) AddMappingWithIP(hostName, privateIP string, m MappingRequest) (Host, error) {
	inv, err := s.Inventory()
	if err != nil {
		return Host{}, err
	}
	var host *Host
	for i := range inv.Hosts {
		if inv.Hosts[i].Name == hostName {
			host = &inv.Hosts[i]
			break
		}
	}
	ip := strings.TrimSpace(privateIP)
	if host != nil {
		if ip == "" {
			ip = host.PrivateIP
		}
		for _, existing := range host.Mappings {
			if strings.EqualFold(existing.Service, m.Service) {
				return Host{}, fmt.Errorf("service already exists: %s", m.Service)
			}
		}
	} else if ip == "" {
		return Host{}, fmt.Errorf("host not found: %s", hostName)
	}

	used := usedPublicPorts(inv)
	proto := strings.ToLower(strings.TrimSpace(m.Protocol))
	if proto == "" {
		proto = "tcp"
	}
	m.Protocol = proto
	if err := validateMapping(m, used); err != nil {
		return Host{}, err
	}
	fields := map[string]any{
		"chain":        "dstnat",
		"action":       "dst-nat",
		"protocol":     proto,
		"dst-address":  s.wanIP,
		"dst-port":     strconv.Itoa(m.PublicPort),
		"to-addresses": ip,
		"to-ports":     strconv.Itoa(m.PrivatePort),
		"comment":      FormatComment(hostName, m.Service),
	}
	if _, err := s.client.AddNAT(fields); err != nil {
		return Host{}, err
	}
	return s.GetHost(hostName)
}

func (s *Service) AddMapping(hostName string, m MappingRequest) (Host, error) {
	return s.AddMappingWithIP(hostName, "", m)
}

func (s *Service) UpdateMapping(hostName, service string, m MappingRequest) (Host, error) {
	h, err := s.GetHost(hostName)
	if err != nil {
		return Host{}, err
	}
	var target *Mapping
	for i := range h.Mappings {
		if strings.EqualFold(h.Mappings[i].Service, service) {
			target = &h.Mappings[i]
			break
		}
	}
	if target == nil {
		return Host{}, fmt.Errorf("mapping not found: %s", service)
	}

	inv, err := s.Inventory()
	if err != nil {
		return Host{}, err
	}
	used := usedPublicPorts(inv)
	delete(used, target.PublicPort)
	if m.Service == "" {
		m.Service = target.Service
	}
	if m.PublicPort == 0 {
		m.PublicPort = target.PublicPort
	}
	if m.PrivatePort == 0 {
		m.PrivatePort = target.PrivatePort
	}
	if m.Protocol == "" {
		m.Protocol = target.Protocol
	}
	if err := validateMapping(m, used); err != nil {
		return Host{}, err
	}
	fields := map[string]any{
		"protocol":     m.Protocol,
		"dst-port":     strconv.Itoa(m.PublicPort),
		"to-ports":     strconv.Itoa(m.PrivatePort),
		"to-addresses": h.PrivateIP,
		"dst-address":  s.wanIP,
		"comment":      FormatComment(hostName, m.Service),
	}
	if err := s.client.PatchNAT(target.RuleID, fields); err != nil {
		return Host{}, err
	}
	return s.GetHost(hostName)
}

func (s *Service) DeleteMapping(hostName, service string) (Host, error) {
	h, err := s.GetHost(hostName)
	if err != nil {
		return Host{}, err
	}
	var deleted bool
	for _, m := range h.Mappings {
		if strings.EqualFold(m.Service, service) {
			if err := s.client.DeleteNAT(m.RuleID); err != nil {
				return Host{}, err
			}
			deleted = true
			break
		}
	}
	if !deleted {
		return Host{}, fmt.Errorf("mapping not found: %s", service)
	}
	remaining, err := s.GetHost(hostName)
	if err != nil {
		// Last mapping removed — host no longer exists on router.
		return Host{Name: hostName, PrivateIP: h.PrivateIP, Mappings: []Mapping{}}, nil
	}
	return remaining, nil
}

func validateMapping(m MappingRequest, used map[int]bool) error {
	svc := strings.TrimSpace(m.Service)
	if svc == "" || strings.Contains(svc, "  ") {
		return fmt.Errorf("service name required")
	}
	if m.PublicPort < 1 || m.PublicPort > 65535 {
		return fmt.Errorf("invalid publicPort")
	}
	if m.PrivatePort < 1 || m.PrivatePort > 65535 {
		return fmt.Errorf("invalid privatePort")
	}
	reserved := map[int]bool{22: true, 23: true, 8291: true}
	if reserved[m.PublicPort] {
		return fmt.Errorf("public port %d is reserved for router management", m.PublicPort)
	}
	if used[m.PublicPort] {
		return fmt.Errorf("public port %d already in use", m.PublicPort)
	}
	proto := strings.ToLower(m.Protocol)
	if proto == "" {
		proto = "tcp"
	}
	if proto != "tcp" && proto != "udp" {
		return fmt.Errorf("protocol must be tcp or udp")
	}
	return nil
}

func usedPublicPorts(inv Inventory) map[int]bool {
	used := map[int]bool{}
	for _, h := range inv.Hosts {
		for _, m := range h.Mappings {
			used[m.PublicPort] = true
		}
	}
	return used
}

func firstPort(s string) string {
	if i := strings.IndexByte(s, '-'); i >= 0 {
		return s[:i]
	}
	if i := strings.IndexByte(s, ','); i >= 0 {
		return s[:i]
	}
	return s
}

func summarizeRule(r mikrotik.NatRule) string {
	return fmt.Sprintf("%s %s %s:%s -> %s:%s",
		mikrotik.Str(r, "action"),
		mikrotik.Str(r, "protocol"),
		mikrotik.Str(r, "dst-address"),
		mikrotik.Str(r, "dst-port"),
		mikrotik.Str(r, "to-addresses"),
		mikrotik.Str(r, "to-ports"),
	)
}

// MoveHost moves a host block to toIndex among managed hosts.
func (s *Service) MoveHost(name string, toIndex int) (Inventory, error) {
	inv, err := s.Inventory()
	if err != nil {
		return Inventory{}, err
	}
	from := -1
	for i, h := range inv.Hosts {
		if h.Name == name {
			from = i
			break
		}
	}
	if from < 0 {
		return Inventory{}, fmt.Errorf("host not found: %s", name)
	}
	if toIndex < 0 {
		toIndex = 0
	}
	if toIndex >= len(inv.Hosts) {
		toIndex = len(inv.Hosts) - 1
	}
	for from > toIndex {
		inv, err = s.moveHostAdjacent(name, "up")
		if err != nil {
			return Inventory{}, err
		}
		from--
	}
	for from < toIndex {
		inv, err = s.moveHostAdjacent(name, "down")
		if err != nil {
			return Inventory{}, err
		}
		from++
	}
	return inv, nil
}

func (s *Service) moveHostAdjacent(name, direction string) (Inventory, error) {
	inv, err := s.Inventory()
	if err != nil {
		return Inventory{}, err
	}
	idx := -1
	for i, h := range inv.Hosts {
		if h.Name == name {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Inventory{}, fmt.Errorf("host not found: %s", name)
	}
	swapWith := idx
	switch direction {
	case "up":
		if idx == 0 {
			return inv, nil
		}
		swapWith = idx - 1
	case "down":
		if idx >= len(inv.Hosts)-1 {
			return inv, nil
		}
		swapWith = idx + 1
	default:
		return Inventory{}, fmt.Errorf("direction must be up or down")
	}

	curr := inv.Hosts[idx]
	other := inv.Hosts[swapWith]
	if len(curr.Mappings) == 0 || len(other.Mappings) == 0 {
		return inv, nil
	}

	if direction == "up" {
		if err := s.moveBlockBefore(ruleIDs(curr.Mappings), other.Mappings[0].RuleID); err != nil {
			return Inventory{}, err
		}
	} else {
		if err := s.moveBlockBefore(ruleIDs(other.Mappings), curr.Mappings[0].RuleID); err != nil {
			return Inventory{}, err
		}
	}
	return s.Inventory()
}

// MoveMapping moves a mapping to toIndex within its host.
func (s *Service) MoveMapping(hostName, service string, toIndex int) (Host, error) {
	h, err := s.GetHost(hostName)
	if err != nil {
		return Host{}, err
	}
	from := -1
	for i, m := range h.Mappings {
		if strings.EqualFold(m.Service, service) {
			from = i
			break
		}
	}
	if from < 0 {
		return Host{}, fmt.Errorf("mapping not found: %s", service)
	}
	if toIndex < 0 {
		toIndex = 0
	}
	if toIndex >= len(h.Mappings) {
		toIndex = len(h.Mappings) - 1
	}
	for from > toIndex {
		h, err = s.moveMappingAdjacent(hostName, service, "up")
		if err != nil {
			return Host{}, err
		}
		from--
	}
	for from < toIndex {
		h, err = s.moveMappingAdjacent(hostName, service, "down")
		if err != nil {
			return Host{}, err
		}
		from++
	}
	return h, nil
}

func (s *Service) moveMappingAdjacent(hostName, service, direction string) (Host, error) {
	h, err := s.GetHost(hostName)
	if err != nil {
		return Host{}, err
	}
	idx := -1
	for i, m := range h.Mappings {
		if strings.EqualFold(m.Service, service) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Host{}, fmt.Errorf("mapping not found: %s", service)
	}
	switch direction {
	case "up":
		if idx == 0 {
			return h, nil
		}
		if err := s.client.MoveNAT(h.Mappings[idx].RuleID, h.Mappings[idx-1].RuleID); err != nil {
			return Host{}, err
		}
	case "down":
		if idx >= len(h.Mappings)-1 {
			return h, nil
		}
		if err := s.client.MoveNAT(h.Mappings[idx+1].RuleID, h.Mappings[idx].RuleID); err != nil {
			return Host{}, err
		}
	default:
		return Host{}, fmt.Errorf("direction must be up or down")
	}
	return s.GetHost(hostName)
}

func ruleIDs(mappings []Mapping) []string {
	ids := make([]string, len(mappings))
	for i, m := range mappings {
		ids[i] = m.RuleID
	}
	return ids
}

func (s *Service) moveBlockBefore(ids []string, destination string) error {
	for i := len(ids) - 1; i >= 0; i-- {
		if err := s.client.MoveNAT(ids[i], destination); err != nil {
			return err
		}
		destination = ids[i]
	}
	return nil
}
