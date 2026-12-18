import {Badge, Combobox, Input, InputBase, useCombobox} from "@mantine/core";

import type * as corev1 from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

export type ColoredOption = {
  label: string;
  value: string;
  color: string;
};

export const SCOPE_OPTIONS: ColoredOption[] = [
  {label: "Все", value: "public", color: "green"},
  {label: "Участник", value: "participant", color: "gray"},
  {label: "Модератор", value: "moderator", color: "yellow"},
];

export const PHASED_SCOPES = [
  {key: "scoreboard", label: "Монитор"},
  {key: "submissions", label: "Список чужих посылок"},
  {key: "sources", label: "Чужой код"},
  {key: "reports", label: "Чужие протоколы тестирования"},
  {key: "tutorials", label: "Разборы задач"},
] as const;

export const FEEDBACK_OPTIONS: ColoredOption[] = [
  {label: "Скрыты", value: "hidden", color: "red"},
  {label: "Вердикт", value: "verdict", color: "yellow"},
  {label: "Протокол по примерам", value: "samples", color: "blue"},
  {label: "Протокол по всем тестам", value: "tests", color: "blue"},
  {label: "Полный, с данными теста", value: "full", color: "green"},
];

export const VISIBILITY_OPTIONS: ColoredOption[] = [
  {label: "Публичный", value: "public", color: "green"},
  {label: "Приватный", value: "private", color: "red"},
];

export const JOIN_POLICY_OPTIONS: ColoredOption[] = [
  {label: "Открытый (свободная регистрация)", value: "open", color: "green"},
  {label: "По заявкам (требуется одобрение)", value: "by_request", color: "blue"},
  {label: "Только по приглашению", value: "invite_only", color: "orange"},
];

export type Scoring = Pick<corev1.ContestModel, "ranking" | "score_policy"> & {penalty: number | ""};

export const PRESETS = [
  {label: "ICPC", value: "icpc", color: "blue", ranking: "icpc", score_policy: "best", penalty: ""},
  {label: "Балльная (IOI)", value: "ioi", color: "green", ranking: "points", score_policy: "best", penalty: 0},
  {label: "Кировская система", value: "kirov", color: "orange", ranking: "points", score_policy: "best", penalty: 1},
  {label: "Классическая OI", value: "oi", color: "cyan", ranking: "points", score_policy: "last", penalty: 0},
  {label: "IOI по подзадачам", value: "subtasks", color: "violet", ranking: "points", score_policy: "best_per_subtask", penalty: 0},
] satisfies Array<ColoredOption & Scoring>;

export const activePreset = ({ranking, score_policy, penalty}: Scoring): string => {
  const choices = PRESETS.filter((preset) =>
    preset.ranking === ranking && (ranking === "icpc" || preset.score_policy === score_policy)
  );
  return (choices.find((preset) => Boolean(preset.penalty) === Boolean(penalty)) ?? choices[0]).value;
};

export const POLICY_OPTIONS: ColoredOption[] = [
  {label: "Лучшая посылка", value: "best", color: "green"},
  {label: "Последняя посылка", value: "last", color: "cyan"},
  {label: "Лучший результат по каждой подзадаче", value: "best_per_subtask", color: "violet"},
];

export const TIE_BREAK_OPTIONS: ColoredOption[] = [
  {label: "Делят место", value: "shared", color: "gray"},
  {label: "Выше тот, кто раньше набрал итоговый балл", value: "time", color: "blue"},
];

export const FREEZE_STATUS_OPTIONS: ColoredOption[] = [
  {label: "Автоматически по таймеру", value: "auto", color: "blue"},
  {label: "Заморожен", value: "frozen", color: "orange"},
  {label: "Разморожен", value: "unfrozen", color: "green"},
];

export const RESERVED_CONTEST_LOGINS = new Set([
  "problems",
  "teams",
  "members",
  "settings",
  "submit",
  "mysubmissions",
  "submissions",
  "monitor",
]);

export const toLocalDatetimeString = (dateStr: string | null | undefined): string => {
  if (!dateStr) {
    return "";
  }
  const date = new Date(dateStr);
  if (isNaN(date.getTime())) {
    return "";
  }
  const pad = (n: number) => n.toString().padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(
    date.getHours()
  )}:${pad(date.getMinutes())}`;
};

interface CustomSelectProps {
  label: string;
  value: string;
  onChange: (value: string) => void;
  options: ColoredOption[];
  description?: string;
}

export const CustomSelect = ({label, value, onChange, options, description}: CustomSelectProps): ReactNode => {
  const combobox = useCombobox({
    onDropdownClose: () => combobox.resetSelectedOption(),
  });

  const selected = options.find((item) => item.value === value);

  return (
    <Input.Wrapper label={label} description={description}>
      <Combobox
        store={combobox}
        onOptionSubmit={(val) => {
          onChange(val);
          combobox.closeDropdown();
        }}
      >
        <Combobox.Target>
          <InputBase
            component="button"
            type="button"
            pointer
            rightSection={<Combobox.Chevron />}
            onClick={() => combobox.toggleDropdown()}
            rightSectionPointerEvents="none"
          >
            {selected && <Badge color={selected.color} variant="filled" tt="none">{selected.label}</Badge>}
          </InputBase>
        </Combobox.Target>
        <Combobox.Dropdown>
          <Combobox.Options>
            {options.map((item) => (
              <Combobox.Option value={item.value} key={item.value}>
                <Badge color={item.color} variant="filled" tt="none">{item.label}</Badge>
              </Combobox.Option>
            ))}
          </Combobox.Options>
        </Combobox.Dropdown>
      </Combobox>
    </Input.Wrapper>
  );
};
