import {Button, Divider, Group, MultiSelect, NumberInput, Stack, Switch, Text, TextInput} from "@mantine/core";
import {useForm} from "@mantine/form";
import {notifications} from "@mantine/notifications";
import {IconPlayerPlay} from "@tabler/icons-react";
import {useQueryClient} from "@tanstack/react-query";
import {useState} from "react";
import {useRevalidator, useNavigate} from "react-router-dom";

import {BookletDiagnostics, DownloadStatementsButton} from "@/components/contests/DownloadStatementsButton";
import {SaveActions} from "@/components/shared/SaveActions";
import {StatusMessage} from "@/components/shared/StatusMessage";
import {api, http} from "@/lib/api";
import {useLanguages} from "@/lib/languages";
import {problemMessage} from "@/lib/problemText";

import {
  activePreset,
  CustomSelect,
  FEEDBACK_OPTIONS,
  FREEZE_STATUS_OPTIONS,
  JOIN_POLICY_OPTIONS,
  PHASED_SCOPES,
  POLICY_OPTIONS,
  PRESETS,
  RESERVED_CONTEST_LOGINS,
  SCOPE_OPTIONS,
  TIE_BREAK_OPTIONS,
  toLocalDatetimeString,
  VISIBILITY_OPTIONS,
  type Scoring,
} from "./contestSettingsOptions";
import classes from "./SettingsSection.module.css";

import type * as corev1 from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

interface SettingsSectionProps {
  contest: corev1.ContestModel;
}

export const SettingsSection = ({contest}: SettingsSectionProps): ReactNode => {
  const navigate = useNavigate();
  const revalidator = useRevalidator();
  const queryClient = useQueryClient();
  const [saving, setSaving] = useState(false);
  const [starting, setStarting] = useState(false);
  const [now, setNow] = useState(() => Date.now());
  const catalog = useLanguages();
  const [statusMessage, setStatusMessage] = useState<{
    type: "success" | "error";
    message: string;
  } | null>(null);

  const form = useForm<{
    login: string;
    title: string;
    place: string;
    description: string;
    visibility: string;
    scoreboard_during: corev1.ContestScope;
    scoreboard_after: corev1.ContestScope;
    submissions_during: corev1.ContestScope;
    submissions_after: corev1.ContestScope;
    sources_during: corev1.ContestScope;
    sources_after: corev1.ContestScope;
    reports_during: corev1.ContestScope;
    reports_after: corev1.ContestScope;
    tutorials_during: corev1.ContestScope;
    tutorials_after: corev1.ContestScope;
    pdfs: corev1.ContestScope;
    feedback_during: corev1.FeedbackLevel;
    feedback_after: corev1.FeedbackLevel;
    freeze_hides_attempts: boolean;
    unfreeze_time: string;
    start_time: string;
    end_time: string;
    freeze_duration_minutes: number | string | undefined | null;
    freeze_status: corev1.UpdateContestRequestModel["freeze_status"];
    join_policy: corev1.UpdateContestRequestModel["join_policy"];
    enable_drafts: boolean;
    enable_upsolving: boolean;
    allow_virtual: boolean;
    pretests: boolean;
    penalty: Scoring["penalty"];
    try_limit: number;
    ignore_ce: boolean;
    show_last_accepted: boolean;
    score_policy: corev1.ContestScorePolicy;
    ranking: corev1.ContestRanking;
    tie_break: corev1.ContestTieBreak;
    hide_statements: boolean;
    languages: string[];
  }>({
    initialValues: {
      login: contest.login || "",
      title: contest.title,
      place: contest.place,
      description: contest.description,
      visibility: contest.visibility,
      join_policy: contest.join_policy,
      enable_drafts: contest.enable_drafts,
      enable_upsolving: contest.enable_upsolving,
      allow_virtual: contest.allow_virtual,
      pretests: contest.pretests,
      penalty: contest.penalty,
      try_limit: contest.try_limit,
      ignore_ce: contest.ignore_ce,
      show_last_accepted: contest.show_last_accepted,
      score_policy: contest.score_policy,
      ranking: contest.ranking,
      tie_break: contest.tie_break,
      hide_statements: contest.hide_statements,
      languages: contest.languages,
      scoreboard_during: contest.scoreboard_during,
      scoreboard_after: contest.scoreboard_after,
      submissions_during: contest.submissions_during,
      submissions_after: contest.submissions_after,
      sources_during: contest.sources_during,
      sources_after: contest.sources_after,
      reports_during: contest.reports_during,
      reports_after: contest.reports_after,
      tutorials_during: contest.tutorials_during,
      tutorials_after: contest.tutorials_after,
      pdfs: contest.pdfs,
      feedback_during: contest.feedback_during,
      feedback_after: contest.feedback_after,
      freeze_hides_attempts: contest.freeze_hides_attempts,
      unfreeze_time: toLocalDatetimeString(contest.unfreeze_time),
      start_time: toLocalDatetimeString(contest.start_time),
      end_time: toLocalDatetimeString(contest.end_time),
      freeze_duration_minutes: contest.freeze_duration_minutes ?? "",
      freeze_status: (contest.freeze_status as corev1.UpdateContestRequestModel["freeze_status"]) || "auto",
    },
    validate: {
      login: (value) => {
        const trimmed = value.trim();
        if (!trimmed) {
          return "Логин контеста обязателен";
        }
        if (trimmed.length < 3 || trimmed.length > 64) {
          return "Логин должен быть от 3 до 64 символов";
        }
        if (!/^[a-z0-9]+(-[a-z0-9]+)*$/.test(trimmed)) {
          return "Логин может содержать только строчные буквы, цифры и дефисы (без дефисов по краям)";
        }
        if (RESERVED_CONTEST_LOGINS.has(trimmed)) {
          return `Логин '${trimmed}' зарезервирован`;
        }
        return null;
      },
      freeze_duration_minutes: (value) =>
        value !== "" && value !== undefined && value !== null && Number(value) < 1
          ? "Длительность заморозки должна быть не меньше минуты"
          : null,
    },
  });

  const handleSave = async (values: typeof form.values) => {
    setSaving(true);
    const freezeDuration =
      values.freeze_duration_minutes !== "" &&
      values.freeze_duration_minutes !== undefined &&
      values.freeze_duration_minutes !== null
        ? Number(values.freeze_duration_minutes)
        : null;

    const newLogin = values.login.trim();
    const payload: corev1.UpdateContestRequestModel = {
      ...values,
      penalty: values.penalty === "" ? null : Number(values.penalty),
      try_limit: Number(values.try_limit),
      login: newLogin !== contest.login ? newLogin : undefined,
      start_time: values.start_time ? new Date(values.start_time).toISOString() : null,
      end_time: values.end_time ? new Date(values.end_time).toISOString() : null,
      unfreeze_time: values.unfreeze_time ? new Date(values.unfreeze_time).toISOString() : null,
      freeze_duration_minutes: freezeDuration,
      freeze_status: values.freeze_status as corev1.UpdateContestRequestModel["freeze_status"],
      join_policy: values.join_policy as corev1.UpdateContestRequestModel["join_policy"],
      enable_drafts: values.enable_drafts,
      enable_upsolving: values.enable_upsolving,
      allow_virtual: values.allow_virtual,
      pretests: values.pretests,
      hide_statements: values.hide_statements,
    };
    const {error} = await http.PATCH("/contests/{contest_id}", {
      params: {path: {contest_id: contest.id}},
      body: payload,
    });
    setSaving(false);

    if (error) {
      console.error("Failed to update contest:", error);
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось обновить настройки"),
        color: "red",
      });
      setStatusMessage({
        type: "error",
        message: "Не удалось обновить настройки",
      });
      return;
    }

    setStatusMessage({
      type: "success",
      message: "Настройки контеста обновлены",
    });
    form.setInitialValues(values);
    form.resetDirty(values);
    void queryClient.invalidateQueries({queryKey: api.queryOptions("get", "/contests/{contest_id}/booklets", {params: {path: {contest_id: contest.id}}}).queryKey});

    if (newLogin && newLogin !== contest.login) {
      navigate(`/${contest.organization_login}/${newLogin}/settings`);
    } else {
      void queryClient.invalidateQueries({
        queryKey: api.queryOptions(
          "get",
          "/organizations/{org_login}/contests/{contest_login}",
          {
            params: {
              path: {
                org_login: contest.organization_login,
                contest_login: contest.login,
              },
            },
          },
        ).queryKey,
      });
      void revalidator.revalidate();
    }
  };

  const startMs = contest.start_time ? Date.parse(contest.start_time) : null;
  const endMs = contest.end_time ? Date.parse(contest.end_time) : null;
  const canStartNow =
    (startMs === null || !Number.isFinite(startMs) || startMs > now) &&
    (endMs === null || !Number.isFinite(endMs) || endMs > now);

  const handleStartNow = async () => {
    setStarting(true);
    const nowIso = new Date().toISOString();
    const {error} = await http.PATCH("/contests/{contest_id}", {
      params: {path: {contest_id: contest.id}},
      body: {start_time: nowIso},
    });
    setStarting(false);

    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось начать контест"),
        color: "red",
      });
      return;
    }

    const localNow = toLocalDatetimeString(nowIso);
    setNow(Date.parse(nowIso));
    const wasDirty = form.isDirty();
    form.setFieldValue("start_time", localNow);
    if (!wasDirty) {
      form.setInitialValues({...form.values, start_time: localNow});
      form.resetDirty({...form.values, start_time: localNow});
    }
    notifications.show({
      message: "Контест начат",
      color: "green",
    });
    void queryClient.invalidateQueries({
      queryKey: api.queryOptions("get", "/contests/{contest_id}/booklets", {params: {path: {contest_id: contest.id}}}).queryKey,
    });
    void queryClient.invalidateQueries({
      queryKey: api.queryOptions(
        "get",
        "/organizations/{org_login}/contests/{contest_login}",
        {
          params: {
            path: {
              org_login: contest.organization_login,
              contest_login: contest.login,
            },
          },
        },
      ).queryKey,
    });
    void revalidator.revalidate();
  };

  return (
    <>
      <form onSubmit={form.onSubmit(handleSave)}>
        <Stack gap="md">
          <Group justify="space-between" wrap="nowrap" className={classes.saveBar}>
            <Text fw={500}>Настройки контеста</Text>
            <SaveActions dirty={form.isDirty()} saving={saving} onReset={form.reset} />
          </Group>
          <TextInput
            label="Название"
            placeholder="Введите название контеста"
            required
            {...form.getInputProps("title")}
          />

          <TextInput
            label="Логин (URL)"
            placeholder="Введите уникальный идентификатор контеста"
            description={`Ссылка: /${contest.organization_login}/${form.values.login || contest.login}`}
            required
            {...form.getInputProps("login")}
          />

          <TextInput
            label="Описание"
            placeholder="Введите описание контеста"
            {...form.getInputProps("description")}
          />

          <TextInput
            label="Место проведения"
            description="Печатается в шапке буклета под названием контеста"
            placeholder="Название организации"
            {...form.getInputProps("place")}
          />

          <Group align="flex-end" gap="sm" wrap="wrap">
            <TextInput
              label="Время начала контеста"
              type="datetime-local"
              style={{flex: 1, minWidth: 220}}
              {...form.getInputProps("start_time")}
            />
            {canStartNow && (
              <Button
                type="button"
                variant="light"
                color="green"
                leftSection={<IconPlayerPlay size={16} />}
                loading={starting}
                disabled={saving}
                onClick={handleStartNow}
              >
                Начать сейчас
              </Button>
            )}
          </Group>

          <TextInput
            label="Время окончания контеста"
            type="datetime-local"
            {...form.getInputProps("end_time")}
          />

          <NumberInput
            label="Заморозка монитора (минут до окончания)"
            min={1}
            clampBehavior="strict"
            {...form.getInputProps("freeze_duration_minutes")}
          />

          <CustomSelect
            label="Режим заморозки"
            value={form.values.freeze_status ?? "auto"}
            onChange={(value) => form.setFieldValue("freeze_status", value as corev1.UpdateContestRequestModel["freeze_status"])}
            options={FREEZE_STATUS_OPTIONS}
          />

          <TextInput
            label="Разморозка монитора"
            description="Пусто — в момент окончания контеста"
            type="datetime-local"
            {...form.getInputProps("unfreeze_time")}
          />

          <Group justify="space-between">
            <Text size="sm">Скрывать попытки после заморозки</Text>
            <Switch
              checked={form.values.freeze_hides_attempts}
              onChange={(event) => form.setFieldValue("freeze_hides_attempts", event.currentTarget.checked)}
            />
          </Group>

          <CustomSelect
            label="Видимость"
            value={form.values.visibility}
            onChange={(value) => form.setFieldValue("visibility", value)}
            options={VISIBILITY_OPTIONS}
          />

          <CustomSelect
            label="Режим участия"
            value={form.values.join_policy ?? "open"}
            onChange={(value) => form.setFieldValue("join_policy", value as corev1.UpdateContestRequestModel["join_policy"])}
            options={JOIN_POLICY_OPTIONS}
            description="В открытом контесте любой авторизованный пользователь может отправлять решения"
          />

          <MultiSelect
            label="Языки"
            description="Конфигурации, в которых участники могут отправлять решения; пусто — все. Программы задач не ограничиваются"
            placeholder={form.values.languages.length === 0 ? "Все языки" : undefined}
            data={catalog.map((language) => ({value: language.id, label: language.name}))}
            value={form.values.languages}
            onChange={(value) => form.setFieldValue("languages", value)}
            clearable
            searchable
          />

          <Group justify="space-between" mt="xs">
            <Text size="sm">Разрешить черновики решений</Text>
            <Switch
              checked={form.values.enable_drafts}
              onChange={(event) => form.setFieldValue("enable_drafts", event.currentTarget.checked)}
            />
          </Group>

          <Group justify="space-between">
            <Text size="sm">Разрешить дорешивание после окончания</Text>
            <Switch
              checked={form.values.enable_upsolving}
              onChange={(event) => form.setFieldValue("enable_upsolving", event.currentTarget.checked)}
            />
          </Group>

          <Group justify="space-between">
            <Stack gap={2}>
              <Text size="sm">Проверять на претестах</Text>
              <Text size="xs" c="dimmed">
                До конца контеста посылки проверяются только на претестах, после — на всех тестах
              </Text>
            </Stack>
            <Switch checked={form.values.pretests} onChange={(event) => form.setFieldValue("pretests", event.currentTarget.checked)} />
          </Group>

          <CustomSelect
            label="Система оценивания"
            description="Выбор системы задаёт способ зачёта и начальный штраф. Их можно изменить ниже."
            value={activePreset(form.values)}
            onChange={(value) => {
              const preset = PRESETS.find((item) => item.value === value);
              if (preset) {
                const {ranking, score_policy, penalty} = preset;
                form.setValues({ranking, score_policy, penalty});
              }
            }}
            options={PRESETS}
          />
          {form.values.ranking === "points" && (
            <CustomSelect label="Зачёт по задаче" options={POLICY_OPTIONS}
              value={form.values.score_policy}
              description={form.values.score_policy === "best_per_subtask"
                ? "Суммируются лучшие баллы групп верхнего уровня. Для несуммируемых групп берётся лучшая посылка."
                : "Стоимость и бонус за полное решение задаются в разделе задач."}
              onChange={(value) => form.setFieldValue("score_policy", value as corev1.ContestScorePolicy)} />
          )}
          <Group grow align="start">
            <NumberInput
              min={0} max={2147483647} allowDecimal={false} placeholder="По умолчанию"
              label={form.values.ranking === "icpc" ? "Штраф за ошибку, минут" : "Штраф за предыдущую попытку, баллов"}
              {...form.getInputProps("penalty")}
            />
            <NumberInput min={0} max={2147483647} allowDecimal={false}
              label="Лимит попыток на задачу" description="0 — без ограничений"
              {...form.getInputProps("try_limit")} />
          </Group>
          <Switch label="Не учитывать ошибки компиляции в штрафе и лимите"
            {...form.getInputProps("ignore_ce", {type: "checkbox"})} />
          <Switch label="Показывать последний AC в мониторе"
            {...form.getInputProps("show_last_accepted", {type: "checkbox"})} />

          {form.values.ranking === "points" && (
            <CustomSelect
              label="Равные суммы баллов"
              value={form.values.tie_break}
              onChange={(value) => form.setFieldValue("tie_break", value as corev1.ContestTieBreak)}
              options={TIE_BREAK_OPTIONS}
            />
          )}

          <Group justify="space-between">
            <Text size="sm">Разрешить виртуальное участие после окончания</Text>
            <Switch
              checked={form.values.allow_virtual}
              onChange={(event) => form.setFieldValue("allow_virtual", event.currentTarget.checked)}
            />
          </Group>

          <Group justify="space-between">
            <Stack gap={2}>
              <Text size="sm">Скрыть условия задач</Text>
              <Text size="xs" c="dimmed">
                Условия задач будут скрыты для участников на сайте (режим очной олимпиады с печатными условиями)
              </Text>
            </Stack>
            <Switch
              checked={form.values.hide_statements}
              onChange={(event) => form.setFieldValue("hide_statements", event.currentTarget.checked)}
            />
          </Group>

          <Divider my="sm" />

          <Group justify="space-between" align="center">
            <Stack gap={2}>
              <Text size="sm" fw={500}>Печатный буклет задач</Text>
              <Text size="xs" c="dimmed">
                PDF со всеми условиями и примерами (LaTeX / olymp.sty)
                собирается заранее после каждого изменения контеста
              </Text>
            </Stack>
            <DownloadStatementsButton
              contestId={contest.id}
              contestLogin={contest.login}
            />
          </Group>
          <BookletDiagnostics contestId={contest.id} />
          <CustomSelect
            label="Кто может скачивать PDF"
            description="Буклет и PDF отдельных задач; модераторы могут всегда"
            value={form.values.pdfs}
            onChange={(value) => form.setFieldValue("pdfs", value as corev1.ContestScope)}
            options={SCOPE_OPTIONS}
          />

          <Divider my="sm" />

          <Text size="sm" fw={500}>Видимость результатов</Text>
          <Text size="xs" c="dimmed">
            Кто видит чужие результаты и разборы во время контеста и после окончания. Модераторы видят всё;
            чужие посылки никогда не показываются подробнее, чем их автору.
          </Text>

          {PHASED_SCOPES.map(({key, label}) => (
            <Group key={key} grow align="flex-start">
              <CustomSelect
                label={`${label}: во время`}
                value={form.values[`${key}_during`]}
                onChange={(value) => form.setFieldValue(`${key}_during`, value as corev1.ContestScope)}
                options={SCOPE_OPTIONS}
              />
              <CustomSelect
                label="после окончания"
                value={form.values[`${key}_after`]}
                onChange={(value) => form.setFieldValue(`${key}_after`, value as corev1.ContestScope)}
                options={SCOPE_OPTIONS}
              />
            </Group>
          ))}

          <Group grow align="flex-start">
            <CustomSelect
              label="Свои результаты: во время"
              value={form.values.feedback_during}
              onChange={(value) => form.setFieldValue("feedback_during", value as corev1.FeedbackLevel)}
              options={FEEDBACK_OPTIONS}
              description={"«Скрыты» — для очных олимпиад: участник видит только факт отправки, "
                + "монитор доступен лишь модераторам"}
            />
            <CustomSelect
              label="после окончания"
              value={form.values.feedback_after}
              onChange={(value) => form.setFieldValue("feedback_after", value as corev1.FeedbackLevel)}
              options={FEEDBACK_OPTIONS}
            />
          </Group>
        </Stack>
      </form>

      <StatusMessage
        type={statusMessage?.type || "success"}
        message={statusMessage?.message || ""}
        opened={!!statusMessage}
        onClose={() => setStatusMessage(null)}
      />
    </>
  );
};
