// shadcn/ui の Button を取り込み、見た目を差し替えた部品（ADR-0040）。アプリに固有の見た目は、使う側の className で足す。
import { Button as ButtonPrimitive } from "@base-ui/react/button";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

const buttonVariants = cva("", {
  variants: {
    variant: {
      default: "border-0 bg-strong text-background enabled:hover:bg-foreground disabled:opacity-60",
      outline: "border border-border bg-card enabled:hover:bg-muted disabled:opacity-60",
      ghost: "border-0 bg-transparent",
    },
    size: {
      default: "min-h-9 rounded-md px-4 text-[14px]",
      chip: "min-h-9 rounded-full px-3.5 text-[13px]",
      none: "",
    },
  },
  defaultVariants: { variant: "default", size: "default" },
});

function Button({ className, variant, size, ...props }: ButtonPrimitive.Props & VariantProps<typeof buttonVariants>) {
  return <ButtonPrimitive data-slot="button" className={cn(buttonVariants({ variant, size }), className)} {...props} />;
}

export { Button, buttonVariants };
