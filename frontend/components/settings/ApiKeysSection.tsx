import {
  Accordion,
  Alert,
  Anchor,
  Badge,
  Button,
  Checkbox,
  Code,
  CopyButton,
  Group,
  Modal,
  PasswordInput,
  SegmentedControl,
  Skeleton,
  Stack,
  Table,
  Text,
  TextInput,
  Title,
  Tooltip,
} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {
  IconAlertTriangle,
  IconCheck,
  IconCopy,
  IconExternalLink,
  IconKey,
  IconPlus,
  IconTrash,
} from "@tabler/icons-react";
import {useMutation, useQuery, useQueryClient} from "@tanstack/react-query";
import {useState, type ReactNode} from "react";

import {http, unwrap} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import type {ApiKeyModel, ApiKeyScope} from "@/contracts/core/v1/schema";

type Props =
  | {kind: "personal"}
  | {kind: "organization"; orgLogin: string};

type ScopeOption = {
  value: ApiKeyScope;
  label: string;
  description: string;
  organizationDescription?: string;
  organizationOnly?: boolean;
};

const SCOPE_OPTIONS: readonly ScopeOption[] = [
  {
    value: "contests:read",
    label: "contests:read",
    description: "Контесты, монитор, объявления, вопросы и /ws/contests",
  },
  {
    value: "contests:write",
    label: "contests:write",
    organizationDescription: "Настройка существующих контестов, объявления и ответы",
    description: "Создание и настройка контестов, задач, объявлений и ответов",
  },
  {
    value: "contests:moderate",
    label: "contests:moderate",
    description: "Блокировка задач участникам, реджадж, модерация посылок и участников",
  },
  {
    value: "submissions:read",
    label: "submissions:read",
    description: "Просмотр всех посылок контеста, выводов и /ws/submissions",
  },
  {
    value: "submissions:import",
    label: "submissions:import",
    description: "Импорт посылок участников в контесты организации (сервисные шлюзы и миграция)",
    organizationOnly: true,
  },
  {
    value: "problems:read",
    label: "problems:read",
    description: "Просмотр банка задач, пакетов, языков и системных библиотек",
  },
  {
    value: "problems:write",
    label: "problems:write",
    organizationDescription: "Редактирование существующих задач, черновики и сборки",
    description: "Разработка задач в мастерской (CLI, MCP, черновики, сборки, /ws/imports)",
  },
  {
    value: "organizations:read",
    label: "organizations:read",
    description: "Чтение организаций, участников, папок и команд",
  },
];

const formatDate = (value?: string): string => {
  if (!value) {
    return "—";
  }
  return new Date(value).toLocaleString("ru-RU", {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
};

const keyStatus = (key: ApiKeyModel): {label: string; color: string; active: boolean} => {
  if (key.revoked_at) {
    return {label: "Отозван", color: "red", active: false};
  }
  if (new Date(key.expires_at).getTime() <= Date.now()) {
    return {label: "Истёк", color: "gray", active: false};
  }
  return {label: "Активен", color: "green", active: true};
};

const INSTALL_SCRIPT_URL = "https://raw.githubusercontent.com/brawler2011/gate/main/install.sh";
const RELEASES_URL = "https://github.com/brawler2011/gate/releases";

const ApiKeyConnections = ({secret, visible}: {secret: string; visible: boolean}): ReactNode => {
  const [client, setClient] = useState("Claude Code");
  const origin = window.location.origin;
  const mcpUrl = `${origin}/mcp`;
  const mcpSnippet = (token: string) => {
    const authorization = `Bearer ${token}`;
    switch (client) {
      case "Codex":
        return `[mcp_servers.gate]
url = "${mcpUrl}"
http_headers = { Authorization = "${authorization}" }
tool_timeout_sec = 620`;
      case "Cursor":
        return JSON.stringify({mcpServers: {gate: {url: mcpUrl, headers: {Authorization: authorization}}}}, null, 2);
      default:
        return `claude mcp add --transport http gate ${mcpUrl} --header "Authorization: ${authorization}"`;
    }
  };
  const cliSnippet = (token: string) =>
    `curl -fsSL ${INSTALL_SCRIPT_URL} | sh\ngate auth login --url ${origin} --token ${token}`;

  return (
    <Accordion variant="contained">
      <Accordion.Item value="cli">
        <Accordion.Control>Подключить CLI</Accordion.Control>
        <Accordion.Panel>
          <Stack gap="xs">
            <Text size="sm">
              Установите <Code>gate</Code> и сохраните ключ (для Windows скачайте архив из{" "}
              <Anchor href={RELEASES_URL} target="_blank" rel="noopener noreferrer">
                GitHub Releases
              </Anchor>
              ).
            </Text>
            <Code block style={{whiteSpace: "pre-wrap", overflowWrap: "anywhere"}}>
              {cliSnippet(visible ? secret : "gate_••••••••")}
            </Code>
            <Text size="xs" c="dimmed">
              Копируется полный ключ. Не публикуйте команду и не сохраняйте её в истории или Git.
            </Text>
            <CopyButton value={cliSnippet(secret)}>
              {({copied, copy}) => (
                <Button
                  variant="light"
                  color={copied ? "teal" : "blue"}
                  leftSection={copied ? <IconCheck size={16} /> : <IconCopy size={16} />}
                  onClick={copy}
                >
                  {copied ? "Скопировано" : "Скопировать с ключом"}
                </Button>
              )}
            </CopyButton>
          </Stack>
        </Accordion.Panel>
      </Accordion.Item>
      <Accordion.Item value="mcp">
        <Accordion.Control>Подключить MCP</Accordion.Control>
        <Accordion.Panel>
          <Stack gap="xs">
            <SegmentedControl
              fullWidth
              data={["Claude Code", "Codex", "Cursor"]}
              value={client}
              onChange={setClient}
            />
            <Text size="sm">
              {client === "Claude Code" && "Выполните команду в терминале."}
              {client === "Codex" && <>Добавьте в <Code>~/.codex/config.toml</Code>.</>}
              {client === "Cursor" && <>Добавьте в <Code>~/.cursor/mcp.json</Code>.</>}
            </Text>
            <Code block style={{whiteSpace: "pre-wrap", overflowWrap: "anywhere"}}>
              {mcpSnippet(visible ? secret : "gate_••••••••")}
            </Code>
            <Text size="xs" c="dimmed">
              Копируется полный ключ. Не публикуйте конфигурацию и не добавляйте её в Git.
            </Text>
            <CopyButton value={mcpSnippet(secret)}>
              {({copied, copy}) => (
                <Button
                  variant="light"
                  color={copied ? "teal" : "blue"}
                  leftSection={copied ? <IconCheck size={16} /> : <IconCopy size={16} />}
                  onClick={copy}
                >
                  {copied ? "Скопировано" : "Скопировать с ключом"}
                </Button>
              )}
            </CopyButton>
          </Stack>
        </Accordion.Panel>
      </Accordion.Item>
    </Accordion>
  );
};

export const ApiKeysSection = (props: Props): ReactNode => {
  const queryClient = useQueryClient();
  const isOrg = props.kind === "organization";
  const queryKey = isOrg ? ["org-api-keys", props.orgLogin] : ["my-api-keys"];

  const [createOpen, setCreateOpen] = useState(false);
  const [name, setName] = useState("");
  const [ttlDays, setTtlDays] = useState<"30" | "90">("90");
  const [selectedScopes, setSelectedScopes] = useState<ApiKeyScope[]>(["contests:read"]);
  const [createdSecret, setCreatedSecret] = useState<{name: string; secret: string} | null>(null);
  const [secretVisible, setSecretVisible] = useState(false);
  const [revokeTarget, setRevokeTarget] = useState<ApiKeyModel | null>(null);

  const {data, isLoading, error} = useQuery({
    queryKey,
    queryFn: async () => {
      if (isOrg) {
        return unwrap(
          http.GET("/organizations/{login}/api-keys", {
            params: {path: {login: props.orgLogin}},
          }),
        );
      }
      return unwrap(http.GET("/users/me/api-keys"));
    },
  });

  const createMutation = useMutation({
    mutationFn: async () => {
      const body = {
        name: name.trim(),
        scopes: selectedScopes,
        ttl_days: Number(ttlDays) as 30 | 90,
      };
      if (isOrg) {
        return unwrap(
          http.POST("/organizations/{login}/api-keys", {
            params: {path: {login: props.orgLogin}},
            body,
          }),
        );
      }
      return unwrap(http.POST("/users/me/api-keys", {body}));
    },
    onSuccess: (res) => {
      void queryClient.invalidateQueries({queryKey});
      setCreateOpen(false);
      setSecretVisible(false);
      setCreatedSecret({name: res.api_key.name, secret: res.secret});
      setName("");
      setTtlDays("90");
      setSelectedScopes(["contests:read"]);
    },
    onError: (err) => {
      notifications.show({
        title: "Не удалось создать ключ",
        message: problemMessage(err, "Ошибка при создании API-ключа"),
        color: "red",
      });
    },
  });

  const revokeMutation = useMutation({
    mutationFn: async (keyId: string) => {
      if (isOrg) {
        await unwrap(
          http.DELETE("/organizations/{login}/api-keys/{key_id}", {
            params: {path: {login: props.orgLogin, key_id: keyId}},
          }),
        );
      } else {
        await unwrap(
          http.DELETE("/users/me/api-keys/{key_id}", {
            params: {path: {key_id: keyId}},
          }),
        );
      }
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({queryKey});
      setRevokeTarget(null);
      notifications.show({
        title: "Ключ отозван",
        message: "API-ключ больше не действителен",
        color: "green",
        icon: <IconCheck size={18} />,
      });
    },
    onError: (err) => {
      notifications.show({
        title: "Не удалось отозвать ключ",
        message: problemMessage(err, "Ошибка при отзыве API-ключа"),
        color: "red",
      });
    },
  });

  const toggleScope = (scope: ApiKeyScope) => {
    setSelectedScopes((prev) =>
      prev.includes(scope) ? prev.filter((item) => item !== scope) : [...prev, scope],
    );
  };

  const keys = data?.items ?? [];

  return (
    <Stack gap="md">
      <Group justify="space-between" align="flex-start" wrap="wrap">
        <div>
          <Title order={3} size="h4">
            {isOrg ? "API-ключи организации" : "Личные API-ключи"}
          </Title>
          <Text c="dimmed" size="sm" mt={4}>
            {isOrg
              ? "Ключ действует только в этой организации. Для создания задач и контестов нужен личный ключ."
              : "Ключи для CLI, MCP и личных скриптов. Действуют с вашими правами, ограниченными выбранными скоупами."}
          </Text>
          <Anchor href="/api/docs" target="_blank" rel="noreferrer" size="sm" mt={4} display="inline-flex" style={{alignItems: "center", gap: 4}}>
            Документация OpenAPI
            <IconExternalLink size={14} />
          </Anchor>
        </div>

        <Button leftSection={<IconPlus size={16} />} onClick={() => setCreateOpen(true)}>
          Создать ключ
        </Button>
      </Group>

      {isLoading && (
        <Stack gap="xs">
          <Skeleton height={44} />
          <Skeleton height={44} />
        </Stack>
      )}

      {error && (
        <Alert color="red" icon={<IconAlertTriangle size={16} />}>
          {problemMessage(error, "Не удалось загрузить список API-ключей")}
        </Alert>
      )}

      {!isLoading && !error && keys.length === 0 && (
        <Alert color="gray" icon={<IconKey size={16} />}>
          API-ключей пока нет. Создайте ключ для подключения бота, CLI или MCP-клиента.
        </Alert>
      )}

      {!isLoading && !error && keys.length > 0 && (
        <Table.ScrollContainer minWidth={680}>
          <Table striped highlightOnHover verticalSpacing="sm">
            <Table.Thead>
              <Table.Tr>
                <Table.Th>Название</Table.Th>
                <Table.Th>Префикс</Table.Th>
                <Table.Th>Права</Table.Th>
                {isOrg && <Table.Th>Создал</Table.Th>}
                <Table.Th>Использовался</Table.Th>
                <Table.Th>Истекает</Table.Th>
                <Table.Th>Статус</Table.Th>
                <Table.Th />
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {keys.map((key) => {
                const status = keyStatus(key);
                return (
                  <Table.Tr key={key.id}>
                    <Table.Td fw={500}>{key.name}</Table.Td>
                    <Table.Td>
                      <Code>{key.prefix}…</Code>
                    </Table.Td>
                    <Table.Td>
                      <Group gap={4} wrap="wrap">
                        {key.scopes.map((scope) => (
                          <Badge key={scope} size="xs" variant="light">
                            {scope}
                          </Badge>
                        ))}
                      </Group>
                    </Table.Td>
                    {isOrg && (
                      <Table.Td>
                        <Text size="sm" c="dimmed">
                          {key.created_by_username ?? "—"}
                        </Text>
                      </Table.Td>
                    )}
                    <Table.Td>
                      <Text size="sm" c="dimmed">
                        {key.last_used_at ? formatDate(key.last_used_at) : "Не использовался"}
                      </Text>
                    </Table.Td>
                    <Table.Td>
                      <Text size="sm" c="dimmed">
                        {formatDate(key.expires_at)}
                      </Text>
                    </Table.Td>
                    <Table.Td>
                      <Badge color={status.color} variant="light" size="sm">
                        {status.label}
                      </Badge>
                    </Table.Td>
                    <Table.Td>
                      {status.active && (
                        <Tooltip label="Отозвать ключ">
                          <Button
                            size="xs"
                            color="red"
                            variant="subtle"
                            leftSection={<IconTrash size={14} />}
                            onClick={() => setRevokeTarget(key)}
                          >
                            Отозвать
                          </Button>
                        </Tooltip>
                      )}
                    </Table.Td>
                  </Table.Tr>
                );
              })}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      )}

      <Modal
        opened={createOpen}
        onClose={() => setCreateOpen(false)}
        title={isOrg ? "Создать API-ключ организации" : "Создать личный API-ключ"}
        size="lg"
      >
        <Stack gap="md">
          <TextInput
            label="Название"
            placeholder={isOrg ? "Например: Telegram-бот монитора" : "Например: Gate CLI на ноутбуке"}
            value={name}
            onChange={(e) => setName(e.currentTarget.value)}
            maxLength={100}
            required
          />

          <div>
            <Text size="sm" fw={500} mb={6}>
              Срок действия
            </Text>
            <SegmentedControl
              value={ttlDays}
              onChange={(val) => setTtlDays(val as "30" | "90")}
              data={[
                {label: "30 дней", value: "30"},
                {label: "90 дней", value: "90"},
              ]}
            />
          </div>

          <div>
            <Text size="sm" fw={500} mb={8}>
              Права доступа (scopes)
            </Text>
            <Stack gap="xs">
              {SCOPE_OPTIONS.filter((opt) => !opt.organizationOnly || isOrg).map((opt) => (
                <Checkbox
                  key={opt.value}
                  checked={selectedScopes.includes(opt.value)}
                  onChange={() => toggleScope(opt.value)}
                  label={
                    <Group gap={8}>
                      <Code>{opt.label}</Code>
                      <Text size="xs" c="dimmed">
                        {isOrg ? (opt.organizationDescription ?? opt.description) : opt.description}
                      </Text>
                    </Group>
                  }
                />
              ))}
            </Stack>
          </div>

          <Group justify="flex-end" mt="xs">
            <Button variant="default" onClick={() => setCreateOpen(false)}>
              Отмена
            </Button>
            <Button
              loading={createMutation.isPending}
              disabled={name.trim().length === 0 || selectedScopes.length === 0}
              onClick={() => createMutation.mutate()}
            >
              Создать
            </Button>
          </Group>
        </Stack>
      </Modal>

      <Modal
        opened={createdSecret !== null}
        onClose={() => {
          setCreatedSecret(null);
          setSecretVisible(false);
        }}
        title="API-ключ создан"
        size="lg"
        closeOnClickOutside={false}
      >
        {createdSecret && (
          <Stack gap="md">
            <Alert color="yellow" icon={<IconAlertTriangle size={16} />}>
              Скопируйте секретный ключ сейчас — после закрытия этого окна посмотреть его повторно будет невозможно.
            </Alert>
            <Text size="sm">
              Ключ <Text span fw={600}>{createdSecret.name}</Text>:
            </Text>
            <Group gap="xs" wrap="nowrap" align="center">
              <PasswordInput
                readOnly
                value={createdSecret.secret}
                visible={secretVisible}
                onVisibilityChange={setSecretVisible}
                aria-label="Секретный API-ключ"
                style={{flex: 1}}
                styles={{input: {fontFamily: "var(--mantine-font-family-monospace)"}}}
              />
              <CopyButton value={createdSecret.secret}>
                {({copied, copy}) => (
                  <Button
                    color={copied ? "teal" : "blue"}
                    variant="light"
                    leftSection={copied ? <IconCheck size={16} /> : <IconCopy size={16} />}
                    onClick={copy}
                  >
                    {copied ? "Скопировано" : "Скопировать"}
                  </Button>
                )}
              </CopyButton>
            </Group>
            <ApiKeyConnections secret={createdSecret.secret} visible={secretVisible} />
            <Group justify="flex-end">
              <Button
                onClick={() => {
                  setCreatedSecret(null);
                  setSecretVisible(false);
                }}
              >
                Готово
              </Button>
            </Group>
          </Stack>
        )}
      </Modal>

      <Modal
        opened={revokeTarget !== null}
        onClose={() => setRevokeTarget(null)}
        title="Отозвать API-ключ?"
      >
        {revokeTarget && (
          <Stack gap="md">
            <Text size="sm">
              Ключ <Text span fw={600}>{revokeTarget.name}</Text> (<Code>{revokeTarget.prefix}…</Code>)
              {" "}немедленно перестанет работать, а активные WebSocket-соединения будут закрыты.
            </Text>
            <Group justify="flex-end">
              <Button variant="default" onClick={() => setRevokeTarget(null)}>
                Отмена
              </Button>
              <Button
                color="red"
                loading={revokeMutation.isPending}
                onClick={() => revokeMutation.mutate(revokeTarget.id)}
              >
                Отозвать
              </Button>
            </Group>
          </Stack>
        )}
      </Modal>
    </Stack>
  );
};
