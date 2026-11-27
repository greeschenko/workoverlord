import { useMemo } from "react";
import { COMMANDS, filterCommands, type CommandContext } from "../commands/registry";
import { ListPicker, type PickerItem } from "./ListPicker";

interface Props {
  open: boolean;
  context: CommandContext;
  onClose: () => void;
}

// ":" palette: enabled commands only (prerequisites are hidden, not shown
// disabled); typing filters label/id/keywords through the shared ListPicker.
export function CommandBar({ open, context, onClose }: Props) {
  const items = useMemo<PickerItem[]>(
    () =>
      filterCommands("", context).map((cmd) => ({
        key: cmd.id,
        primary: cmd.label,
        meta: cmd.keys,
        keywords: cmd.keywords?.join(" "),
      })),
    [context],
  );

  return (
    <ListPicker
      open={open}
      items={items}
      placeholder="command (type to filter, Ctrl+j/k, Enter)"
      emptyText="No matching command"
      onClose={onClose}
      onPick={(id) => {
        onClose();
        COMMANDS.find((cmd) => cmd.id === id)?.run(context);
      }}
    />
  );
}
