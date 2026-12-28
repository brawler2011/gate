import {Alert, Button, Group, Modal, Stack, Text, TextInput} from '@mantine/core';
import {useDisclosure} from '@mantine/hooks';
import {notifications} from '@mantine/notifications';
import {IconAlertTriangle} from '@tabler/icons-react';
import {useState} from 'react';
import {useNavigate} from "react-router-dom";

import {http} from '@/lib/api';
import {problemMessage} from "@/lib/problemText";

import type {ReactNode} from "react";

type Props = { orgLogin: string; orgName: string };

export const OrgDangerZone = ({orgLogin, orgName}: Props): ReactNode => {
  const [opened, {open, close}] = useDisclosure(false);
  const [confirm, setConfirm] = useState('');
  const [loading, setLoading] = useState(false);
  const navigate = useNavigate();

  const handleDelete = async () => {
    setLoading(true);
    const {error} = await http.DELETE("/organizations/{login}", {
      params: {path: {login: orgLogin}},
    });
    setLoading(false);
    if (error) {
      notifications.show({title: 'Ошибка', message: problemMessage(error, "Не удалось удалить организацию"), color: 'red'});
      return;
    }
    navigate('/orgs');
  };

  return (
    <>
      <Alert color="red" title="Опасная зона" icon={<IconAlertTriangle size={16} />}>
        <Stack gap="sm">
          <Text size="sm">Удаление организации необратимо. Все данные будут потеряны.</Text>
          <Button
            variant="default"
            onClick={open}
            w="fit-content"
            styles={{root: {color: "var(--mantine-color-red-5)"}}}
          >
            Удалить организацию
          </Button>
        </Stack>
      </Alert>

      <Modal opened={opened} onClose={close} title="Подтвердите удаление" centered>
        <Stack>
          <Text size="sm">
            Введите <strong>{orgName}</strong> для подтверждения:
          </Text>
          <TextInput
            placeholder={orgName}
            value={confirm}
            onChange={(e) => setConfirm(e.currentTarget.value)}
          />
          <Group justify="flex-end">
            <Button variant="default" onClick={close}>Отмена</Button>
            <Button
              color="red"
              loading={loading}
              disabled={confirm !== orgName}
              onClick={handleDelete}
            >
              Удалить
            </Button>
          </Group>
        </Stack>
      </Modal>
    </>
  );
};
