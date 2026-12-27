import {ActionIcon, Center, Group, Loader, Stack, Table, Text} from "@mantine/core";
import {IconEdit, IconTrash} from "@tabler/icons-react";
import {type ReactNode} from "react";

import tableClasses from "./DataTable.module.css";

interface EntityColumn<T> {
  header: string;
  accessorKey?: keyof T;
  render?: (item: T) => ReactNode;
  width?: number | string;
  align?: "left" | "center" | "right";
}

export interface EntityManagementTableProps<T> {
  items: T[];
  loading?: boolean;
  emptyMessage?: string;
  emptyIcon?: ReactNode;
  getItemKey: (item: T) => string;
  columns: EntityColumn<T>[];
  onEdit?: (item: T) => void;
  onDelete?: (item: T) => void;
  deletingId?: string | null;
  canEdit?: (item: T) => boolean;
  canDelete?: (item: T) => boolean;
}

export const EntityManagementTable = <T,>({
  items,
  loading = false,
  emptyMessage = "Список пуст",
  emptyIcon,
  getItemKey,
  columns,
  onEdit,
  onDelete,
  deletingId,
  canEdit,
  canDelete,
}: EntityManagementTableProps<T>): ReactNode => {
  if (loading) {
    return (
      <Center py="xl">
        <Loader size="md" />
      </Center>
    );
  }

  if (items.length === 0) {
    return (
      <Center py="xl">
        <Stack align="center" gap="xs">
          {emptyIcon}
          <Text c="dimmed" size="sm">
            {emptyMessage}
          </Text>
        </Stack>
      </Center>
    );
  }

  const renderCellContent = (col: EntityColumn<T>, item: T): ReactNode => {
    if (col.render) {
      return col.render(item);
    }
    if (col.accessorKey) {
      return String(item[col.accessorKey] ?? "");
    }
    return null;
  };

  const hasActions = Boolean(onEdit || onDelete);

  return (
    <div className={tableClasses.tableContainer}>
      <Table.ScrollContainer minWidth={500} type="native">
        <Table className={tableClasses.table}>
          <Table.Thead className={tableClasses.thead}>
            <Table.Tr>
              {columns.map((col, index) => (
                <Table.Th key={index} style={{width: col.width, textAlign: col.align}}>
                  {col.header}
                </Table.Th>
              ))}
              {hasActions && <Table.Th style={{width: 100, textAlign: "right"}}>Действия</Table.Th>}
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody className={tableClasses.tbody}>
            {items.map((item) => {
              const key = getItemKey(item);
              const isDeleting = deletingId === key;
              const allowEdit = canEdit ? canEdit(item) : Boolean(onEdit);
              const allowDelete = canDelete ? canDelete(item) : Boolean(onDelete);

              return (
                <Table.Tr key={key}>
                  {columns.map((col, colIdx) => (
                    <Table.Td key={colIdx} style={{textAlign: col.align}}>
                      {renderCellContent(col, item)}
                    </Table.Td>
                  ))}
                  {hasActions && (
                    <Table.Td style={{textAlign: "right"}}>
                      <Group gap="xs" justify="flex-end" wrap="nowrap">
                        {allowEdit && onEdit && (
                          <ActionIcon
                            variant="subtle"
                            color="gray"
                            size="sm"
                            onClick={() => onEdit(item)}
                          >
                            <IconEdit size={16} />
                          </ActionIcon>
                        )}
                        {allowDelete && onDelete && (
                          <ActionIcon
                            variant="subtle"
                            color="red"
                            size="sm"
                            loading={isDeleting}
                            onClick={() => onDelete(item)}
                          >
                            <IconTrash size={16} />
                          </ActionIcon>
                        )}
                      </Group>
                    </Table.Td>
                  )}
                </Table.Tr>
              );
            })}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
    </div>
  );
};
