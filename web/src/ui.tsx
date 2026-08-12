import {
  type DragEvent,
  type HTMLAttributes,
  type ReactNode,
  useRef,
  useState,
} from "react";
import type { ButtonHTMLAttributes, InputHTMLAttributes, SelectHTMLAttributes } from "react";
import { Link, type LinkProps } from "react-router-dom";

export function cx(...parts: Array<string | false | null | undefined>) {
  return parts.filter(Boolean).join(" ");
}

export const fieldClass = cx(
  "w-full min-h-10 rounded-lg border border-line bg-input px-3 py-2.5 text-[0.95rem] text-ink",
  "caret-accent outline-none appearance-none",
  "placeholder:text-[#66788f]",
  "focus:border-accent focus:shadow-[0_0_0_3px_rgba(61,156,240,0.18)]"
);

const btnBase =
  "inline-flex items-center justify-center rounded-lg border px-3.5 py-2 transition hover:-translate-y-px disabled:opacity-60 disabled:hover:translate-y-0";

export function Button({
  variant = "default",
  className,
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: "default" | "primary" | "danger" | "ghost";
}) {
  const variants = {
    default: "border-line bg-soft text-ink hover:border-[#35506c]",
    primary: "border-transparent bg-gradient-to-b from-accent to-accent-2 font-semibold text-[#041018]",
    danger: "border-[#6b3030] bg-transparent text-[#ffb4b4]",
    ghost: "border-transparent bg-transparent text-ink",
  };
  return <button className={cx(btnBase, variants[variant], className)} {...props} />;
}

export function ButtonLink({
  variant = "default",
  className,
  ...props
}: LinkProps & { variant?: "default" | "primary" | "danger" | "ghost" }) {
  const variants = {
    default: "border-line bg-soft text-ink hover:border-[#35506c]",
    primary: "border-transparent bg-gradient-to-b from-accent to-accent-2 font-semibold text-[#041018]",
    danger: "border-[#6b3030] bg-transparent text-[#ffb4b4]",
    ghost: "border-transparent bg-transparent text-ink",
  };
  return <Link className={cx(btnBase, variants[variant], className)} {...props} />;
}

export function Panel({ children, className }: { children: ReactNode; className?: string }) {
  return <div className={cx("rounded-xl border border-line bg-elev p-4", className)}>{children}</div>;
}

export function Field({
  label,
  children,
  className,
}: {
  label: string;
  children: ReactNode;
  className?: string;
}) {
  return (
    <label className={cx("grid gap-1.5 text-sm text-mute", className)}>
      {label}
      {children}
    </label>
  );
}

export function Input(props: InputHTMLAttributes<HTMLInputElement>) {
  return <input {...props} className={cx(fieldClass, props.className)} />;
}

export function Select(props: SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <select {...props} className={cx(fieldClass, props.className)}>
      {props.children}
    </select>
  );
}

export function Badge({
  children,
  tone = "neutral",
}: {
  children: ReactNode;
  tone?: "neutral" | "ok" | "warn" | "err";
}) {
  const tones = {
    neutral: "border-line text-mute",
    ok: "border-[#2a5a44] text-ok",
    warn: "border-[#6a5530] text-warn",
    err: "border-[#6a3030] text-danger",
  };
  return (
    <span className={cx("inline-flex items-center rounded-full border px-2.5 py-0.5 text-xs", tones[tone])}>
      {children}
    </span>
  );
}

export function ErrorBox({ children }: { children: ReactNode }) {
  return (
    <div className="rounded-lg border border-[#5a2a2a] bg-[#2a1515] px-3.5 py-2.5 text-[#ffb4b4]">{children}</div>
  );
}

export function Modal({
  children,
  onClose,
  wide,
}: {
  children: ReactNode;
  onClose: () => void;
  wide?: boolean;
}) {
  return (
    <div
      className="fixed inset-0 z-50 grid place-items-center bg-black/60 p-4 animate-[fade_0.2s_ease]"
      onClick={onClose}
    >
      <div
        className={cx(
          "max-h-[min(90vh,900px)] w-full overflow-auto rounded-xl border border-line bg-elev p-5 animate-[rise_0.25s_ease]",
          wide ? "max-w-[720px]" : "max-w-[560px]"
        )}
        onClick={(e) => e.stopPropagation()}
      >
        {children}
      </div>
    </div>
  );
}

export function PageHeader({
  title,
  subtitle,
  action,
  mono,
}: {
  title: string;
  subtitle?: string;
  action?: ReactNode;
  mono?: boolean;
}) {
  return (
    <div className="flex flex-wrap items-start justify-between gap-3">
      <div>
        <h1 className={cx("m-0 mb-1.5 text-[1.6rem] font-semibold", mono && "font-mono")}>{title}</h1>
        {subtitle && <p className="m-0 mb-0 text-mute">{subtitle}</p>}
      </div>
      {action}
    </div>
  );
}

export function DataTable({ children }: { children: ReactNode }) {
  return <table className="w-full border-collapse">{children}</table>;
}

export function Th({ children }: { children?: ReactNode }) {
  return <th className="border-b border-line px-2.5 py-2.5 text-left text-sm font-medium text-mute">{children}</th>;
}

export function Td({
  children,
  mono,
  className,
  colSpan,
}: {
  children?: ReactNode;
  mono?: boolean;
  className?: string;
  colSpan?: number;
}) {
  return (
    <td
      colSpan={colSpan}
      className={cx("border-b border-line px-2.5 py-2.5 align-middle", mono && "font-mono", className)}
    >
      {children}
    </td>
  );
}

export function DragHandle(props: HTMLAttributes<HTMLSpanElement>) {
  return (
    <span
      {...props}
      className={cx(
        "inline-flex cursor-grab select-none px-1.5 py-1 text-mute active:cursor-grabbing",
        props.className
      )}
      title="Sürükleyerek sırala"
      aria-label="Sürükleyerek sırala"
    >
      ⋮⋮
    </span>
  );
}

export function useRowDragReorder(onReorder: (from: number, to: number) => void | Promise<void>) {
  const dragFrom = useRef<number | null>(null);
  const [over, setOver] = useState<number | null>(null);
  const [busy, setBusy] = useState(false);

  const handleProps = (index: number) => ({
    draggable: !busy,
    onDragStart: (e: DragEvent) => {
      e.stopPropagation();
      dragFrom.current = index;
      e.dataTransfer.effectAllowed = "move";
      e.dataTransfer.setData("text/plain", String(index));
      setOver(index);
    },
    onDragEnd: () => {
      dragFrom.current = null;
      setOver(null);
    },
  });

  const rowProps = (index: number) => ({
    onDragOver: (e: DragEvent) => {
      e.preventDefault();
      e.dataTransfer.dropEffect = "move";
      if (over !== index) setOver(index);
    },
    onDragLeave: () => {
      if (over === index) setOver(null);
    },
    onDrop: async (e: DragEvent) => {
      e.preventDefault();
      e.stopPropagation();
      const from = dragFrom.current;
      setOver(null);
      dragFrom.current = null;
      if (from == null || from === index || busy) return;
      setBusy(true);
      try {
        await onReorder(from, index);
      } finally {
        setBusy(false);
      }
    },
    className: cx(
      over === index && "bg-accent/15 outline outline-1 outline-accent/40",
      busy && "opacity-70"
    ),
  });

  return { handleProps, rowProps, busy, over };
}
