import {
  Alert,
  Avatar,
  Box,
  Button,
  Container,
  Divider,
  FileButton,
  Group,
  PasswordInput,
  Stack,
  Text,
  TextInput,
  Title,
} from "@mantine/core";
import {useForm} from "@mantine/form";
import {notifications} from "@mantine/notifications";
import {IconCheck, IconKey, IconLink, IconShieldLock, IconTrash, IconUpload, IconUser} from "@tabler/icons-react";
import {useRef, useState, type ReactNode} from "react";
import {Link, useSearchParams} from "react-router-dom";

import {getOrgSettingsNavTabStyles} from "@/components/orgs/OrgSettingsNavShared";
import {ApiKeysSection} from "@/components/settings/ApiKeysSection";
import {ClaimTemporaryAccountSection} from "@/components/users/ClaimTemporaryAccountSection";
import {useSession} from "@/contexts/SessionContext";
import {api} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";
import {userAvatarUrl} from "@/lib/routes";
import {APP_COLORS} from "@/lib/theme/colors";

import type {UserModel} from "@/contracts/core/v1/schema";

type Props = {
  initialUser: UserModel;
};

const SECTIONS = [
  {key: "account", label: "Аккаунт", icon: IconUser},
  {key: "security", label: "Безопасность", icon: IconShieldLock},
  {key: "api-keys", label: "API-ключи", icon: IconKey},
  {key: "accounts", label: "Олимпиадные аккаунты", icon: IconLink},
] as const;

type SectionKey = (typeof SECTIONS)[number]["key"];

const isSectionKey = (value: string | null): value is SectionKey =>
  SECTIONS.some((section) => section.key === value);

export const UserSettingsContent = ({initialUser}: Props): ReactNode => {
  const [searchParams] = useSearchParams();
  const rawSection = searchParams.get("section");

  const {user: sessionUser, setUser} = useSession();
  const user = sessionUser || initialUser;
  const managed = user.kind === "managed";
  const sections = SECTIONS.filter(({key}) => !managed || key === "account" || key === "security");
  const activeSection = isSectionKey(rawSection) && sections.some(({key}) => key === rawSection) ? rawSection : "account";

  const [passwordLoading, setPasswordLoading] = useState(false);
  const passwordForm = useForm({
    initialValues: {
      oldPassword: "",
      newPassword: "",
      confirmNewPassword: "",
    },
    validate: {
      oldPassword: (value) => (!value ? "Введите текущий пароль" : null),
      newPassword: (value) =>
        value.length < 8 ? "Пароль должен содержать не менее 8 символов" : null,
      confirmNewPassword: (value, values) =>
        value !== values.newPassword ? "Пароли не совпадают" : null,
    },
  });

  const [emailLoading, setEmailLoading] = useState(false);
  const [emailChangeSuccess, setEmailChangeSuccess] = useState<string | null>(null);
  const [resendLoading, setResendLoading] = useState(false);
  const [avatarLoading, setAvatarLoading] = useState(false);
  const resetAvatarRef = useRef<() => void>(null);

  const handleUploadAvatar = async (file: File | null) => {
    if (!file) {
      return;
    }
    setAvatarLoading(true);
    try {
      const body = new FormData();
      body.append("avatar", file);
      const {data, error} = await api.POST("/users/{username}/avatar", {
        params: {path: {username: user.username}},
        body: body as unknown as {avatar: string},
      });
      if (error || !data) {
        notifications.show({
          title: "Ошибка загрузки аватара",
          message: problemMessage(error, "Не удалось загрузить аватар"),
          color: "red",
        });
        return;
      }
      setUser({...user, img_id: data.img_id});
      notifications.show({
        title: "Аватар обновлён",
        message: "Изображение профиля сохранено",
        color: "green",
        icon: <IconCheck size={18} />,
      });
    } catch {
      notifications.show({
        title: "Ошибка",
        message: "Не удалось подключиться к серверу",
        color: "red",
      });
    } finally {
      resetAvatarRef.current?.();
      setAvatarLoading(false);
    }
  };

  const handleDeleteAvatar = async () => {
    setAvatarLoading(true);
    try {
      const {error} = await api.DELETE("/users/{username}/avatar", {
        params: {path: {username: user.username}},
      });
      if (error) {
        notifications.show({
          title: "Ошибка удаления аватара",
          message: problemMessage(error, "Не удалось удалить аватар"),
          color: "red",
        });
        return;
      }
      setUser({...user, img_id: undefined});
      notifications.show({
        title: "Аватар удалён",
        message: "Изображение профиля сброшено",
        color: "green",
        icon: <IconCheck size={18} />,
      });
    } catch {
      notifications.show({
        title: "Ошибка",
        message: "Не удалось подключиться к серверу",
        color: "red",
      });
    } finally {
      setAvatarLoading(false);
    }
  };

  const emailForm = useForm({
    initialValues: {
      currentPassword: "",
      newEmail: "",
    },
    validate: {
      currentPassword: (value) => (!value ? "Введите текущий пароль" : null),
      newEmail: (value) =>
        !/^\S+@\S+\.\S+$/.test(value) ? "Некорректный email" : null,
    },
  });

  const handleChangePassword = async (values: typeof passwordForm.values) => {
    setPasswordLoading(true);
    try {
      const {data, error} = await api.POST("/users/me/change-password", {
        body: {
          old_password: values.oldPassword,
          new_password: values.newPassword,
        },
      });

      if (error) {
        notifications.show({
          title: "Ошибка смены пароля",
          message: problemMessage(error, "Неверный текущий пароль"),
          color: "red",
        });
        return;
      }

      if (data?.user) {
        setUser(data.user);
      }

      notifications.show({
        title: "Пароль изменён",
        message: "Пароль успешно обновлён. Все остальные сессии завершены.",
        color: "green",
        icon: <IconCheck size={18} />,
      });
      passwordForm.reset();
    } catch {
      notifications.show({
        title: "Ошибка",
        message: "Не удалось подключиться к серверу",
        color: "red",
      });
    } finally {
      setPasswordLoading(false);
    }
  };

  const handleRequestEmailChange = async (values: typeof emailForm.values) => {
    setEmailLoading(true);
    setEmailChangeSuccess(null);
    try {
      const {error} = await api.POST("/users/me/request-email-change", {
        body: {
          password: values.currentPassword,
          new_email: values.newEmail.trim(),
        },
      });

      if (error) {
        notifications.show({
          title: "Ошибка смены email",
          message: problemMessage(error, "Не удалось запросить смену почты"),
          color: "red",
        });
        return;
      }

      setEmailChangeSuccess(values.newEmail.trim());
      emailForm.reset();
      notifications.show({
        title: "Письмо отправлено",
        message: `Ссылка для подтверждения отправлена на ${values.newEmail.trim()}`,
        color: "green",
        icon: <IconCheck size={18} />,
      });
    } catch {
      notifications.show({
        title: "Ошибка",
        message: "Не удалось подключиться к серверу",
        color: "red",
      });
    } finally {
      setEmailLoading(false);
    }
  };

  const handleResendCurrentEmailVerification = async () => {
    if (!user.email) {
      return;
    }
    setResendLoading(true);
    try {
      const {error} = await api.POST("/auth/resend-verification", {
        body: {identifier: user.email},
      });
      if (!error) {
        notifications.show({
          title: "Письмо отправлено",
          message: `Ссылка для подтверждения отправлена на ${user.email}`,
          color: "green",
          icon: <IconCheck size={18} />,
        });
      } else {
        notifications.show({
          title: "Ошибка",
          message: problemMessage(error, "Не удалось отправить письмо"),
          color: "red",
        });
      }
    } catch {
      notifications.show({
        title: "Ошибка",
        message: "Не удалось подключиться к серверу",
        color: "red",
      });
    } finally {
      setResendLoading(false);
    }
  };

  return (
    <Container size="lg" px={0} pb="xl">
      <Stack gap="lg">
        <Title order={2}>Настройки</Title>

        <Group align="flex-start" gap="xl" wrap="nowrap">
          <Box w={240} style={{flexShrink: 0}} visibleFrom="sm">
            <Stack gap="xs">
              {sections.map(({key, label, icon: Icon}) => {
                const isActive = activeSection === key;
                return (
                  <Button
                    key={key}
                    component={Link}
                    to={key === "account" ? "/settings" : `/settings?section=${key}`}
                    style={{textDecoration: "none"}}
                    variant="transparent"
                    size="sm"
                    leftSection={<Icon size={18} color="currentColor" />}
                    fullWidth
                    justify="flex-start"
                    data-active={isActive || undefined}
                    styles={getOrgSettingsNavTabStyles(isActive)}
                  >
                    {label}
                  </Button>
                );
              })}
            </Stack>
          </Box>

          <Box style={{flex: 1, minWidth: 0}}>
            <Box hiddenFrom="sm" mb="md">
              <Group gap="xs" wrap="wrap">
                {sections.map(({key, label, icon: Icon}) => {
                  const isActive = activeSection === key;
                  return (
                    <Button
                      key={key}
                      component={Link}
                      to={key === "account" ? "/settings" : `/settings?section=${key}`}
                      style={{textDecoration: "none"}}
                      variant="transparent"
                      size="xs"
                      leftSection={<Icon size={16} color="currentColor" />}
                      data-active={isActive || undefined}
                      styles={getOrgSettingsNavTabStyles(isActive)}
                    >
                      {label}
                    </Button>
                  );
                })}
              </Group>
            </Box>

            {activeSection === "account" && (
              <Stack gap="lg" maw={600}>
                <Stack gap="md">
                  <Title order={3} size="h4">
                    Аватар
                  </Title>
                  <Group align="center" gap="lg" wrap="wrap">
                    <Avatar
                      src={userAvatarUrl(user.username, user.img_id)}
                      size={72}
                      radius="xl"
                      color={APP_COLORS.users}
                    >
                      {user.username?.[0]?.toUpperCase() ?? "?"}
                    </Avatar>
                    <Stack gap={6}>
                      <Group gap="xs">
                        <FileButton
                          resetRef={resetAvatarRef}
                          onChange={handleUploadAvatar}
                          accept="image/png,image/jpeg,image/gif,image/webp"
                        >
                          {(props) => (
                            <Button
                              {...props}
                              size="xs"
                              variant="default"
                              leftSection={<IconUpload size={14} />}
                              loading={avatarLoading}
                            >
                              {user.img_id ? "Сменить" : "Загрузить"}
                            </Button>
                          )}
                        </FileButton>
                        {user.img_id && (
                          <Button
                            size="xs"
                            variant="subtle"
                            color="red"
                            leftSection={<IconTrash size={14} />}
                            loading={avatarLoading}
                            onClick={handleDeleteAvatar}
                          >
                            Удалить
                          </Button>
                        )}
                      </Group>
                      <Text size="xs" c="dimmed">
                        PNG, JPEG, GIF или WebP
                      </Text>
                    </Stack>
                  </Group>
                </Stack>

                <Divider />

                <Stack gap="sm">
                  <Title order={3} size="h4">
                    Основные данные
                  </Title>
                  <Group justify="space-between" py={4}>
                    <Text size="sm" c="dimmed">
                      Имя пользователя
                    </Text>
                    <Text size="sm" fw={500}>
                      @{user.username}
                    </Text>
                  </Group>
                  <Group justify="space-between" align="center" py={4} wrap="wrap">
                    <Text size="sm" c="dimmed">
                      Email
                    </Text>
                    <Group gap="xs">
                      <Text size="sm">{user.email || "Не указан"}</Text>
                      {user.email && !user.is_email_verified && (
                        <Button
                          size="compact-xs"
                          variant="light"
                          color="orange"
                          loading={resendLoading}
                          onClick={handleResendCurrentEmailVerification}
                        >
                          Подтвердить
                        </Button>
                      )}
                    </Group>
                  </Group>
                  <Group justify="space-between" py={4}>
                    <Text size="sm" c="dimmed">
                      Дата регистрации
                    </Text>
                    <Text size="sm">
                      {new Date(user.created_at).toLocaleDateString("ru-RU", {
                        year: "numeric",
                        month: "long",
                        day: "numeric",
                      })}
                    </Text>
                  </Group>
                </Stack>
              </Stack>
            )}

            {activeSection === "security" && managed && <Alert>Паролем и электронной почтой управляет администратор организации.</Alert>}
            {activeSection === "security" && !managed && !user.email && (
              <Alert mb="md">Добавьте электронную почту, чтобы восстановить пароль, если забудете его.</Alert>
            )}
            {activeSection === "security" && !managed && (
              <Stack gap="xl" maw={600}>
                <Stack gap="md">
                  <div>
                    <Title order={3} size="h4">
                      Смена email
                    </Title>
                    <Text c="dimmed" size="sm" mt={4}>
                      На новый адрес придёт ссылка для подтверждения. До перехода по ней активен текущий адрес.
                    </Text>
                  </div>

                  {emailChangeSuccess && (
                    <Alert
                      icon={<IconCheck size={16} />}
                      color="green"
                      title="Письмо отправлено"
                    >
                      Подтвердите смену по ссылке, отправленной на <b>{emailChangeSuccess}</b>.
                    </Alert>
                  )}

                  <form onSubmit={emailForm.onSubmit(handleRequestEmailChange)}>
                    <Stack gap="sm">
                      <TextInput
                        label="Новый email"
                        placeholder="new-email@example.com"
                        type="email"
                        required
                        {...emailForm.getInputProps("newEmail")}
                      />
                      <PasswordInput
                        label="Текущий пароль"
                        placeholder="Введите пароль для подтверждения"
                        required
                        {...emailForm.getInputProps("currentPassword")}
                      />
                      <Group justify="flex-end" mt="xs">
                        <Button type="submit" loading={emailLoading}>
                          Изменить email
                        </Button>
                      </Group>
                    </Stack>
                  </form>
                </Stack>

                <Divider />

                <Stack gap="md">
                  <div>
                    <Title order={3} size="h4">
                      Смена пароля
                    </Title>
                    <Text c="dimmed" size="sm" mt={4}>
                      После смены пароля все остальные активные сессии будут завершены.
                    </Text>
                  </div>

                  <form onSubmit={passwordForm.onSubmit(handleChangePassword)}>
                    <Stack gap="sm">
                      <PasswordInput
                        label="Текущий пароль"
                        placeholder="Введите текущий пароль"
                        required
                        {...passwordForm.getInputProps("oldPassword")}
                      />
                      <PasswordInput
                        label="Новый пароль"
                        placeholder="Не менее 8 символов"
                        required
                        {...passwordForm.getInputProps("newPassword")}
                      />
                      <PasswordInput
                        label="Подтверждение пароля"
                        placeholder="Повторите новый пароль"
                        required
                        {...passwordForm.getInputProps("confirmNewPassword")}
                      />
                      <Group justify="flex-end" mt="xs">
                        <Button type="submit" loading={passwordLoading}>
                          Изменить пароль
                        </Button>
                      </Group>
                    </Stack>
                  </form>
                </Stack>
              </Stack>
            )}

            {activeSection === "api-keys" && (
              <ApiKeysSection kind="personal" />
            )}

            {activeSection === "accounts" && (
              <Box maw={720}>
                <ClaimTemporaryAccountSection />
              </Box>
            )}
          </Box>
        </Group>
      </Stack>
    </Container>
  );
};
