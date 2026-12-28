import {Group, Select, Stack, Text, TextInput, Textarea} from '@mantine/core';
import {useForm} from '@mantine/form';
import {notifications} from '@mantine/notifications';
import {useQueryClient} from "@tanstack/react-query";
import {useState, type ReactNode} from 'react';
import {useRevalidator, useNavigate} from "react-router-dom";

import {SaveActions} from '@/components/shared/SaveActions';
import {type UpdateOrganizationRequestModel, type OrganizationModel} from '@/contracts/core/v1/schema';
import {api, http} from '@/lib/api';
import {problemMessage} from "@/lib/problemText";

type Props = { org: OrganizationModel };

const TIME_ZONES = ["UTC", ...Intl.supportedValuesOf("timeZone").filter((zone) => zone !== "UTC")];

const JOIN_POLICY_OPTIONS = [
  {label: "По заявкам (требуется одобрение)", value: "by_request"},
  {label: "Открытая (любой может вступить напрямую)", value: "open"},
  {label: "Только по приглашениям", value: "invite_only"},
];

export const OrgSettingsForm = ({org}: Props): ReactNode => {
  const navigate = useNavigate();
  const revalidator = useRevalidator();
  const queryClient = useQueryClient();
  const [saving, setSaving] = useState(false);

  const form = useForm({
    initialValues: {
      name: org.name,
      login: org.login,
      description: org.description ?? '',
      join_policy: org.join_policy ?? 'by_request',
      time_zone: org.time_zone,
    },
    validate: {
      name: (v) => v.trim().length === 0 ? 'Название обязательно' : null,
      login: (v) => {
        const trimmed = v.trim();
        if (trimmed.length === 0) {
          return 'Логин обязателен';
        }
        if (trimmed.length < 3) {
          return 'Логин должен содержать не менее 3 символов';
        }
        if (trimmed.length > 32) {
          return 'Логин не должен превышать 32 символа';
        }
        if (trimmed.startsWith('@')) {
          return 'Логин не может начинаться с @';
        }
        if (!/^[a-z0-9][a-z0-9-]{1,30}[a-z0-9]$/.test(trimmed)) {
          return 'Логин может содержать только строчные латинские буквы, цифры и дефисы';
        }
        return null;
      },
    },
  });

  const handleSave = async (values: typeof form.values) => {
    setSaving(true);
    const trimmedLogin = values.login.trim();
    const {error} = await http.PATCH("/organizations/{login}", {
      params: {path: {login: org.login}},
      body: {
        name: values.name.trim(),
        login: trimmedLogin,
        description: values.description,
        join_policy: values.join_policy as UpdateOrganizationRequestModel["join_policy"],
        time_zone: values.time_zone,
      },
    });
    setSaving(false);
    if (error) {
      notifications.show({title: 'Ошибка', message: problemMessage(error, "Не удалось обновить настройки"), color: 'red'});
      return;
    }
    notifications.show({title: 'Готово', message: 'Настройки обновлены', color: 'green'});
    form.setInitialValues(values);
    form.resetDirty(values);
    if (trimmedLogin !== org.login) {
      navigate(`/${trimmedLogin}/settings`);
    } else {
      void queryClient.invalidateQueries({
        queryKey: api.queryOptions("get", "/organizations/{login}", {
          params: {path: {login: org.login}},
        }).queryKey,
      });
      void revalidator.revalidate();
    }
  };

  return (
    <form onSubmit={form.onSubmit(handleSave)}>
      <Stack gap="md">
        <Group justify="space-between" wrap="nowrap">
          <Text fw={500}>Настройки организации</Text>
          <SaveActions dirty={form.isDirty()} saving={saving} onReset={form.reset} />
        </Group>
        <TextInput label="Название" required {...form.getInputProps('name')} />
        <TextInput label="Логин (URL)" required {...form.getInputProps('login')} />
        <Select
          label="Политика вступления"
          description="Определяет, как новые участники могут присоединяться к организации"
          data={JOIN_POLICY_OPTIONS}
          {...form.getInputProps('join_policy')}
        />
        <Select
          label="Часовой пояс"
          description="В нём печатается дата контеста в буклетах"
          data={TIME_ZONES}
          searchable
          allowDeselect={false}
          {...form.getInputProps('time_zone')}
        />
        <Textarea label="Описание" autosize minRows={2} {...form.getInputProps('description')} />
      </Stack>
    </form>
  );
};
