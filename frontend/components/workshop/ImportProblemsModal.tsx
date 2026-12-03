import {Button, FileInput, Modal, Stack, Text} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {IconUpload} from "@tabler/icons-react";
import {useState, useTransition} from "react";
import {useNavigate, useRevalidator} from "react-router-dom";

import {api} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import type {OrganizationModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type Props = {
  opened: boolean;
  onClose: () => void;
  org: OrganizationModel;
};

export const ImportProblemsModal = ({opened, onClose, org}: Props): ReactNode => {
  const navigate = useNavigate();
  const revalidator = useRevalidator();
  const [packageFile, setPackageFile] = useState<File | null>(null);
  const [isImporting, startImport] = useTransition();

  const handleImport = () => {
    if (!packageFile) {
      return;
    }
    startImport(async () => {
      const body = new FormData();
      body.append("package", packageFile);
      const {data, error} = await api.POST("/problems/import", {
        params: {query: {organization_id: org.id}},
        body: body as unknown as {package: string},
      });
      if (error || !data) {
        notifications.show({
          title: "Ошибка импорта",
          message: problemMessage(error, "Не удалось импортировать архив"),
          color: "red",
        });
        return;
      }
      setPackageFile(null);
      onClose();
      if (data.problems.length === 1) {
        navigate(`/${org.login}/problems/${data.problems[0].id}`);
        return;
      }
      notifications.show({
        title: "Архив импортирован",
        message: `Создано задач: ${data.problems.length}`,
        color: "green",
      });
      void revalidator.revalidate();
    });
  };

  return (
    <Modal opened={opened} onClose={onClose} title="Импорт архива">
      <Stack gap="md">
        <Text size="sm" c="dimmed">
          Каждая задача архива станет новой задачей: пакет Polygon, PCMS2, ICPC, TPS или Gate даёт одну задачу,
          контест ejudge — по задаче на каждую.
        </Text>
        <FileInput
          label="Архив"
          placeholder="Выберите .zip файл"
          accept=".zip,application/zip"
          value={packageFile}
          onChange={setPackageFile}
        />
        <Button
          leftSection={<IconUpload size={16} />}
          onClick={handleImport}
          disabled={!packageFile}
          loading={isImporting}
        >
          Импортировать
        </Button>
      </Stack>
    </Modal>
  );
};
