import {ActionIcon, Badge, Box, Group, Table, Text, Tooltip} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {IconDeviceDesktop, IconEdit, IconFileCode, IconRefresh, IconTrash} from "@tabler/icons-react";
import {useState} from "react";
import {useNavigate} from "react-router-dom";

import classes from "@/components/shared/DataTable.module.css";
import {DeleteConfirmationModal} from "@/components/shared/DeleteConfirmationModal";
import {TruncatedWithCopy} from '@/components/shared/TruncatedWithCopy';
import {http} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import type {ContestModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type AdminContestsTableProps = {
  contests: ContestModel[];
  onDeleteContest: (contest: {id: string; organization_login: string; login: string}) => Promise<void>;
};

const getVisibilityDisplay = (visibility: string) => {
  if (visibility === "public") {
    return {label: "Публичный", color: "green"};
  }
  return {label: "Приватный", color: "gray"};
};

export const AdminContestsTable = ({contests, onDeleteContest}: AdminContestsTableProps): ReactNode => {
  const navigate = useNavigate();
  const [deleteModalOpened, setDeleteModalOpened] = useState(false);
  const [contestToDelete, setContestToDelete] = useState<ContestModel | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [rejudgingId, setRejudgingId] = useState<string | null>(null);

  const handleRowClick = (contest: ContestModel) => {
    navigate(`/${contest.organization_login}/${contest.login}`);
  };

  const handleEditClick = (e: React.MouseEvent, contest: ContestModel) => {
    e.stopPropagation();
    navigate(`/${contest.organization_login}/${contest.login}/settings`);
  };

  const handleSubmissionsClick = (e: React.MouseEvent, contestId: string) => {
    e.stopPropagation();
    navigate(`/admin/submissions?contestId=${contestId}`);
  };

  const handleMonitorClick = (e: React.MouseEvent, contest: ContestModel) => {
    e.stopPropagation();
    navigate(`/${contest.organization_login}/${contest.login}/monitor`);
  };

  const handleRejudgeContest = async (e: React.MouseEvent, contest: ContestModel) => {
    e.stopPropagation();
    setRejudgingId(contest.id);
    try {
      const {error: err} = await http.POST(
        "/contests/{contest_id}/rejudge",
        {
          params: {
            path: {
              contest_id: contest.id,
            },
          },
        },
      );
      if (err) {
        notifications.show({
          title: "Ошибка",
          message: problemMessage(err, "Не удалось запустить перепроверку контеста"),
          color: "red",
        });
        return;
      }
      notifications.show({
        title: "Успех",
        message: "Перепроверка всех посылок контеста запущена",
        color: "green",
      });
    } finally {
      setRejudgingId(null);
    }
  };

  const handleDeleteClick = (e: React.MouseEvent, contest: ContestModel) => {
    e.stopPropagation();
    setContestToDelete(contest);
    setDeleteModalOpened(true);
  };

  const handleDeleteConfirm = async () => {
    if (!contestToDelete) {
      return;
    }

    setDeletingId(contestToDelete.id);
    try {
      await onDeleteContest(contestToDelete);
    } finally {
      setDeletingId(null);
      setContestToDelete(null);
    }
  };

  return (
    <>
      <Box className={classes.tableContainer}>
        <Table className={classes.table} verticalSpacing="xs">
          <Table.Thead className={classes.thead}>
            <Table.Tr>
              <Table.Th style={{width: "25%"}}>Название</Table.Th>
              <Table.Th style={{width: "12%"}}>ID</Table.Th>
              <Table.Th style={{width: "12%"}}>Видимость</Table.Th>
              <Table.Th style={{width: "15%"}}>Организация</Table.Th>
              <Table.Th style={{width: "15%"}}>Дата создания</Table.Th>
              <Table.Th style={{width: "21%"}}>Действия</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody className={`${classes.tbody} ${classes.tbodyClickable}`}>
            {contests.map((contest) => {
              const visibilityDisplay = getVisibilityDisplay(contest.visibility);
              return (
                <Table.Tr
                  key={contest.id}
                  className={classes.clickableRow}
                  onClick={() => handleRowClick(contest)}
                >
                  <Table.Td>
                    <Text className={classes.titleCell} lineClamp={1}>
                      {contest.title}
                    </Text>
                  </Table.Td>
                  <Table.Td>
                    <TruncatedWithCopy value={contest.id} />
                  </Table.Td>
                  <Table.Td>
                    <Badge
                      variant="light"
                      color={visibilityDisplay.color}
                      tt="none"
                      size="sm"
                    >
                      {visibilityDisplay.label}
                    </Badge>
                  </Table.Td>
                  <Table.Td>
                    <Badge variant="light" color="blue" tt="none" size="sm">
                      {contest.organization_login}
                    </Badge>
                  </Table.Td>
                  <Table.Td>
                    <Text className={classes.dateCell}>
                      {new Date(contest.created_at).toLocaleDateString("ru-RU")}
                    </Text>
                  </Table.Td>
                  <Table.Td className={classes.actionsCell}>
                    <Group gap="xs" wrap="nowrap">
                      <Tooltip label="Посылки контеста">
                        <ActionIcon
                          color="indigo"
                          variant="subtle"
                          onClick={(e) => handleSubmissionsClick(e, contest.id)}
                        >
                          <IconFileCode size={16} />
                        </ActionIcon>
                      </Tooltip>
                      <Tooltip label="Монитор результатов">
                        <ActionIcon
                          color="teal"
                          variant="subtle"
                          onClick={(e) => handleMonitorClick(e, contest)}
                        >
                          <IconDeviceDesktop size={16} />
                        </ActionIcon>
                      </Tooltip>
                      <Tooltip label="Перепроверить все посылки контеста">
                        <ActionIcon
                          color="orange"
                          variant="subtle"
                          loading={rejudgingId === contest.id}
                          onClick={(e) => handleRejudgeContest(e, contest)}
                        >
                          <IconRefresh size={16} />
                        </ActionIcon>
                      </Tooltip>
                      <Tooltip label="Редактировать контест">
                        <ActionIcon
                          color="blue"
                          variant="subtle"
                          onClick={(e) => handleEditClick(e, contest)}
                        >
                          <IconEdit size={16} />
                        </ActionIcon>
                      </Tooltip>
                      <Tooltip label="Удалить контест">
                        <ActionIcon
                          color="red"
                          variant="subtle"
                          onClick={(e) => handleDeleteClick(e, contest)}
                          loading={deletingId === contest.id}
                        >
                          <IconTrash size={16} />
                        </ActionIcon>
                      </Tooltip>
                    </Group>
                  </Table.Td>
                </Table.Tr>
              );
            })}
          </Table.Tbody>
        </Table>
      </Box>

      {contestToDelete && (
        <DeleteConfirmationModal
          opened={deleteModalOpened}
          onClose={() => {
            setDeleteModalOpened(false);
            setContestToDelete(null);
          }}
          title="Удалить контест"
          label="Контест"
          name={contestToDelete.title}
          warning="Все данные контеста будут удалены."
          onSubmit={handleDeleteConfirm}
        />
      )}
    </>
  );
};
