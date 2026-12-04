import {
  Alert,
  Button,
  Container,
  Divider,
  Group,
  Loader,
  Progress,
  Radio,
  Select,
  SimpleGrid,
  Stack,
  Text,
  TextInput,
  Title,
} from "@mantine/core";
import {Dropzone} from "@mantine/dropzone";
import {IconFileZip, IconTemplate, IconUpload} from "@tabler/icons-react";
import {useState} from "react";
import {useNavigate, useParams} from "react-router-dom";

import {DefaultLayout} from "@/components/shared/DefaultLayout";
import {useSession} from "@/contexts/SessionContext";
import {api} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import type {ProblemTemplateModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type Start = "template" | "archive";

// fetch cannot report upload progress, so the archive goes through XMLHttpRequest.
const uploadFetch = (onProgress: (percent: number) => void) => (input: Request): Promise<Response> =>
  new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open(input.method, input.url);
    xhr.withCredentials = true;
    input.headers.forEach((value, key) => xhr.setRequestHeader(key, value));
    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable) {
        onProgress(Math.round((event.loaded / event.total) * 100));
      }
    };
    xhr.onload = () => {
      const headers = new Headers();
      for (const line of xhr.getAllResponseHeaders().trim().split(/[\r\n]+/)) {
        const at = line.indexOf(":");
        if (at > 0) {
          headers.append(line.slice(0, at).trim(), line.slice(at + 1).trim());
        }
      }
      resolve(new Response(xhr.responseText, {status: xhr.status, statusText: xhr.statusText, headers}));
    };
    xhr.onerror = () => reject(new TypeError("Network error"));
    xhr.send(input.body as unknown as XMLHttpRequestBodyInit);
  });

const TemplateCards = ({title, templates}: {title: string; templates: ProblemTemplateModel[]}): ReactNode =>
  templates.length === 0 ? null : (
    <Stack gap="xs">
      <Text size="sm" fw={500} c="dimmed">{title}</Text>
      <SimpleGrid cols={{base: 1, sm: 2}} spacing="sm">
        {templates.map((t) => (
          <Radio.Card key={t.id} value={t.id} radius="md" p="md">
            <Group wrap="nowrap" align="flex-start">
              <Radio.Indicator />
              <div>
                <Text fw={500}>{t.title}</Text>
                <Text size="sm" c="dimmed">{t.description}</Text>
              </div>
            </Group>
          </Radio.Card>
        ))}
      </SimpleGrid>
    </Stack>
  );

const NewProblemPage = (): ReactNode => {
  const {slug} = useParams() as {slug: string};
  const {user} = useSession();
  const navigate = useNavigate();
  const orgs = api.useQuery("get", "/organizations", {params: {query: {page: 1, pageSize: 100}}});
  const creatable = (orgs.data?.organizations ?? []).filter((o) => o.permissions.create);
  const [orgLogin, setOrgLogin] = useState(slug);
  const org = creatable.find((o) => o.login === orgLogin);
  const [title, setTitle] = useState("");
  const [start, setStart] = useState<Start>("template");
  const [templateId, setTemplateId] = useState<string | null>(null);
  const [archive, setArchive] = useState<File | null>(null);
  const [uploaded, setUploaded] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  const templates = api.useQuery(
    "get",
    "/problem-templates",
    {params: {query: {organization_id: org?.id}}},
    {enabled: Boolean(org)},
  );
  const builtin = (templates.data ?? []).filter((t) => t.is_builtin);
  const own = (templates.data ?? []).filter((t) => !t.is_builtin);

  const ready = Boolean(org) && (start === "template" ? Boolean(templateId && title.trim()) : Boolean(archive));

  const submit = async () => {
    if (!org || !ready) {
      return;
    }
    setPending(true);
    setError(null);
    try {
      if (start === "template") {
        const {data, error: err} = await api.POST("/problems", {
          params: {query: {title: title.trim(), organization_id: org.id, template_id: templateId!}},
        });
        if (err || !data) {
          setError(problemMessage(err, "Не удалось создать задачу"));
          return;
        }
        navigate(`/${org.login}/problems/${data.id}`);
        return;
      }
      const body = new FormData();
      body.append("package", archive!);
      if (title.trim()) {
        body.append("title", title.trim());
      }
      setUploaded(0);
      const {data, error: err} = await api.POST("/problem-imports", {
        params: {query: {organization_id: org.id}},
        body: body as unknown as {package: string},
        fetch: uploadFetch(setUploaded),
      });
      if (err || !data) {
        setError(problemMessage(err, "Не удалось загрузить архив"));
        return;
      }
      navigate(`/${org.login}/imports/${data.id}`);
    } finally {
      setPending(false);
      setUploaded(null);
    }
  };

  return (
    <DefaultLayout headerUser={user}>
      <title>Новая задача</title>
      <Container size="md" py="xl">
        <Stack gap="lg">
          <div>
            <Title order={2}>Новая задача</Title>
            <Text c="dimmed">Начните с шаблона или импортируйте готовый пакет задачи.</Text>
          </div>
          <Divider />
          <Group align="flex-start" grow>
            <Select
              label="Организация"
              required
              data={creatable.map((o) => ({value: o.login, label: o.name}))}
              value={org ? orgLogin : null}
              onChange={(value) => {
                setOrgLogin(value ?? "");
                setTemplateId(null);
              }}
              rightSection={orgs.isPending ? <Loader size="xs" /> : undefined}
              allowDeselect={false}
            />
            <TextInput
              label="Название"
              required={start === "template"}
              placeholder={start === "archive" ? "Из пакета" : undefined}
              description={start === "archive" ? "Для архива с одной задачей" : undefined}
              value={title}
              onChange={(e) => setTitle(e.currentTarget.value)}
            />
          </Group>

          <Radio.Group label="Как начать" value={start} onChange={(value) => setStart(value as Start)}>
            <SimpleGrid cols={2} spacing="sm" mt="xs">
              <Radio.Card value="template" radius="md" p="md">
                <Group wrap="nowrap">
                  <IconTemplate size={24} />
                  <div>
                    <Text fw={500}>Из шаблона</Text>
                    <Text size="sm" c="dimmed">Пустая задача или готовый пример</Text>
                  </div>
                </Group>
              </Radio.Card>
              <Radio.Card value="archive" radius="md" p="md">
                <Group wrap="nowrap">
                  <IconFileZip size={24} />
                  <div>
                    <Text fw={500}>Из архива пакета</Text>
                    <Text size="sm" c="dimmed">Polygon, PCMS2, ICPC, TPS, ejudge или Gate</Text>
                  </div>
                </Group>
              </Radio.Card>
            </SimpleGrid>
          </Radio.Group>

          {start === "template" && (
            <Radio.Group value={templateId} onChange={setTemplateId}>
              <Stack gap="md">
                {templates.isPending && org && <Loader size="sm" />}
                <TemplateCards title="Системные шаблоны" templates={builtin} />
                <TemplateCards title="Шаблоны организации" templates={own} />
              </Stack>
            </Radio.Group>
          )}

          {start === "archive" && (
            <Stack gap="xs">
              <Dropzone
                onDrop={(files) => setArchive(files[0] ?? null)}
                accept={["application/zip", "application/x-zip-compressed"]}
                multiple={false}
                disabled={pending}
              >
                <Group justify="center" gap="md" mih={120} style={{pointerEvents: "none"}}>
                  <IconUpload size={32} />
                  <div>
                    <Text fw={500}>{archive ? archive.name : "Перетащите .zip или нажмите, чтобы выбрать"}</Text>
                    <Text size="sm" c="dimmed">
                      {archive
                        ? `${(archive.size / 1024 / 1024).toFixed(1)} МБ`
                        : "Каждая задача архива станет новой задачей: контест ejudge даст по задаче на каждую"}
                    </Text>
                  </div>
                </Group>
              </Dropzone>
              {uploaded !== null && (
                <Stack gap={4}>
                  <Progress value={uploaded} animated={uploaded < 100} />
                  <Text size="xs" c="dimmed">Загрузка архива: {uploaded}%</Text>
                </Stack>
              )}
            </Stack>
          )}

          {error && <Alert color="red" variant="light">{error}</Alert>}
          <Divider />
          <Group justify="flex-end">
            <Button onClick={() => void submit()} disabled={!ready} loading={pending}>
              {start === "template" ? "Создать задачу" : "Импортировать"}
            </Button>
          </Group>
        </Stack>
      </Container>
    </DefaultLayout>
  );
};

export default NewProblemPage;
