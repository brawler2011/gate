import {ActionIcon, Badge, Button, Tooltip} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {
  IconAdjustments,
  IconBooks,
  IconBox,
  IconCheck,
  IconCode,
  IconFileText,
  IconLayoutSidebarLeftCollapse,
  IconLayoutSidebarLeftExpand,
  IconListCheck,
  IconPackage,
  IconPlayerPlay,
  IconPlayerStop,
  IconShieldCheck,
  IconTable,
  IconTerminal2,
  IconTrash,
  IconUsers,
} from "@tabler/icons-react";
import {useMutation, useQueryClient} from "@tanstack/react-query";
import clsx from "clsx";
import {useState, type ReactNode} from "react";
import {Link, useLocation, useNavigate} from "react-router-dom";

import {DeleteProblemModal, useDeleteProblem} from "@/components/problems/DeleteProblemModal";
import {http, unwrap} from "@/lib/api";

import {isInteractive} from "./draft/draftOps";
import {errorMessage, useProblemDraft} from "./draft/useDraft";
import {ForkProblemButton} from "./ForkProblemButton";
import {isBuildActive, useProblemBuilds} from "./useProblemBuilds";
import {useWorkshopContext} from "./WorkshopContext";
import classes from "./WorkshopShell.module.css";

import type {ProblemBuildSummary} from "@/contracts/core/v1/schema";

type Props = {
  slug: string;
  problemId: string;
  problemTitle: string;
  canDelete?: boolean;
  children: ReactNode;
};

type NavItemDef = {
  key: string;
  label: string;
  icon: ReactNode;
  meta?: string | number;
  dot?: "ok" | "warn" | "err" | "run";
};

const BUILD_BADGE: Record<ProblemBuildSummary["state"], {color: string; label: string; dot: "ok" | "warn" | "err" | "run"}> = {
  queued: {color: "gray", label: "В очереди", dot: "run"},
  running: {color: "blue", label: "Сборка…", dot: "run"},
  succeeded: {color: "green", label: "Собрано", dot: "ok"},
  failed: {color: "red", label: "Ошибка сборки", dot: "err"},
  cancelled: {color: "yellow", label: "Отменена", dot: "warn"},
};

const activeSegment = (pathname: string, basePath: string): string => {
  if (pathname === basePath || pathname === `${basePath}/`) {
    return "general";
  }
  return pathname.replace(`${basePath}/`, "").split("/")[0] || "general";
};

export const WorkshopShell = ({slug, problemId, problemTitle, canDelete = false, children}: Props): ReactNode => {
  const {pathname} = useLocation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const ctx = useWorkshopContext();
  const draft = useProblemDraft(problemId);
  const builds = useProblemBuilds(problemId);
  const [deleteOpened, setDeleteOpened] = useState(false);
  const deleteProblem = useDeleteProblem(problemId, slug);

  const basePath = `/${slug}/problems/${problemId}`;
  const active = activeSegment(pathname, basePath);
  const latestBuild = builds.data?.[0];
  const activeBuild = builds.data?.find(isBuildActive);

  const buildMutation = useMutation({
    mutationFn: async () => {
      if (!draft.data) {
        throw new Error("Черновик ещё не загружен");
      }
      return unwrap(
        http.POST("/problems/{id}/packages/build", {
          params: {path: {id: problemId}},
          body: {expected_revision: draft.data.revision},
        }),
      );
    },
    onSuccess: () => {
      notifications.show({title: "Сборка запущена", message: "", color: "blue"});
      void queryClient.invalidateQueries({queryKey: ["problem-builds", problemId]});
      void queryClient.invalidateQueries({queryKey: ["problem-packages", problemId]});
    },
    onError: (error) => {
      notifications.show({
        title: "Не удалось запустить сборку",
        message: errorMessage(error, draft.data),
        color: "red",
        style: {whiteSpace: "pre-line"},
      });
    },
  });

  const cancelMutation = useMutation({
    mutationFn: (buildId: string) =>
      unwrap(http.PATCH("/problems/{id}/builds/{buildId}", {params: {path: {id: problemId, buildId}}, body: {status: "cancelled"}})),
    onSuccess: () => {
      notifications.show({title: "Сборка отменена", message: "", color: "yellow"});
      void queryClient.invalidateQueries({queryKey: ["problem-builds", problemId]});
    },
  });

  const d = draft.data;
  const interactive = d ? isInteractive(d.type) : false;

  const taskItems: NavItemDef[] = [
    {key: "general", label: "Общее", icon: <IconAdjustments size={15} />},
    {
      key: "statement",
      label: "Условие",
      icon: <IconFileText size={15} />,
      meta: d && d.statements.length > 0 ? d.statements.length : undefined,
    },
    {
      key: "tests",
      label: "Тесты",
      icon: <IconListCheck size={15} />,
      meta: d ? d.tests.length : undefined,
      dot: d && d.tests.length > 0 ? "ok" : undefined,
    },
  ];

  const programItems: NavItemDef[] = [
    {
      key: "solutions",
      label: "Решения",
      icon: <IconCode size={15} />,
      meta: d ? d.solutions.length : undefined,
      dot: d && d.main_solution ? "ok" : undefined,
    },
    {
      key: "checkers",
      label: "Чекер",
      icon: <IconCheck size={15} />,
      meta: d?.checker?.standard || undefined,
      dot: d?.checker ? "ok" : undefined,
    },
    {
      key: "validators",
      label: "Валидаторы",
      icon: <IconShieldCheck size={15} />,
      meta: d && d.validators.length > 0 ? d.validators.length : undefined,
      dot: d && d.validators.length > 0 ? "ok" : undefined,
    },
    {
      key: "generators",
      label: "Генераторы",
      icon: <IconTerminal2 size={15} />,
      meta: d && d.generators.length > 0 ? d.generators.length : undefined,
    },
    ...(interactive
      ? [
        {
          key: "interactors",
          label: "Интерактор",
          icon: <IconBox size={15} />,
          dot: d?.interactor ? ("ok" as const) : ("warn" as const),
        },
      ]
      : []),
    {
      key: "lib",
      label: "Библиотека",
      icon: <IconBooks size={15} />,
      meta: d && Object.keys(d.library).length > 0 ? Object.keys(d.library).length : undefined,
    },
  ];

  const releaseItems: NavItemDef[] = [
    {
      key: "invocations",
      label: "Запуски",
      icon: <IconTable size={15} />,
      dot: latestBuild ? BUILD_BADGE[latestBuild.state].dot : undefined,
    },
    {
      key: "packages",
      label: "Пакеты",
      icon: <IconPackage size={15} />,
      dot: latestBuild ? BUILD_BADGE[latestBuild.state].dot : undefined,
    },
    {key: "access", label: "Доступ", icon: <IconUsers size={15} />},
  ];

  const toPath = (key: string) => (key === "general" ? basePath : `${basePath}/${key}`);
  const DOT_CLASS: Record<"ok" | "warn" | "err" | "run", string | undefined> = {
    ok: classes.dotOk,
    warn: classes.dotWarn,
    err: classes.dotErr,
    run: classes.dotRun,
  };
  const renderDot = (dot?: "ok" | "warn" | "err" | "run") => {
    if (!dot) {
      return null;
    }
    return <span className={clsx(classes.statusDot, DOT_CLASS[dot])} />;
  };

  const renderGroup = (title: string, items: NavItemDef[]) => (
    <div>
      <div className={classes.navGroupTitle}>{title}</div>
      <div className={classes.navList}>
        {items.map((item) => (
          <div key={item.key}>
            <Link
              to={toPath(item.key)}
              className={clsx(classes.navItem, active === item.key && classes.navItemActive)}
            >
              <span className={classes.navItemLeft}>
                {item.icon}
                <span>{item.label}</span>
              </span>
              {(item.meta !== undefined || item.dot) && (
                <span className={classes.navItemMeta}>
                  {item.meta !== undefined && <span>{item.meta}</span>}
                  {renderDot(item.dot)}
                </span>
              )}
            </Link>
            {item.key === "solutions" && d && d.solutions.length > 0 && d.solutions.length <= 8 && (
              <div className={classes.navSub}>
                {d.solutions.map((sol) => (
                  <Link
                    key={sol.name}
                    to={`${basePath}/solutions?component=${encodeURIComponent(sol.name)}`}
                    className={classes.navSubItem}
                  >
                    <span>
                      {d.main_solution === sol.name ? "★ " : ""}
                      {sol.name}
                    </span>
                    <span>{sol.verdicts[0] ?? "—"}</span>
                  </Link>
                ))}
              </div>
            )}
          </div>
        ))}
      </div>
    </div>
  );

  const sidebarOpen = ctx?.sidebarOpen ?? true;
  const latestBadge = latestBuild ? BUILD_BADGE[latestBuild.state] : null;

  return (
    <div className={classes.shell}>
      <div className={classes.topbar}>
        <div className={classes.topbarGroup}>
          <Tooltip label={sidebarOpen ? "Скрыть панель (Ctrl+B)" : "Показать панель (Ctrl+B)"} position="bottom">
            <ActionIcon
              variant="subtle"
              color="gray"
              size="sm"
              aria-label="Переключить боковую панель"
              onClick={() => ctx?.toggleSidebar()}
            >
              {sidebarOpen ? <IconLayoutSidebarLeftCollapse size={16} /> : <IconLayoutSidebarLeftExpand size={16} />}
            </ActionIcon>
          </Tooltip>
          <span className={classes.problemTitle}>{d?.title || problemTitle}</span>
          {ctx?.hasUnsaved && (
            <Badge size="xs" variant="light" color="orange">
              Не сохранено
            </Badge>
          )}
          {latestBadge && (
            <Badge
              size="xs"
              variant="light"
              color={latestBadge.color}
              style={{cursor: "pointer"}}
              onClick={() => void navigate(`${basePath}/packages`)}
            >
              {latestBadge.label}
            </Badge>
          )}
        </div>

        <div className={classes.topbarGroup}>
          <ForkProblemButton problemId={problemId} />
          {activeBuild ? (
            <Button
              size="xs"
              variant="light"
              color="yellow"
              leftSection={<IconPlayerStop size={14} />}
              loading={cancelMutation.isPending}
              onClick={() => cancelMutation.mutate(activeBuild.id)}
            >
              Отменить сборку
            </Button>
          ) : (
            <Button
              size="xs"
              leftSection={<IconPlayerPlay size={14} />}
              loading={buildMutation.isPending}
              disabled={!d}
              onClick={() => buildMutation.mutate()}
            >
              Собрать
            </Button>
          )}
          {canDelete && (
            <Tooltip label="Удалить задачу" position="bottom">
              <ActionIcon
                variant="subtle"
                color="red"
                size="sm"
                aria-label="Удалить задачу"
                onClick={() => setDeleteOpened(true)}
              >
                <IconTrash size={16} />
              </ActionIcon>
            </Tooltip>
          )}
        </div>
      </div>

      <div className={classes.body}>
        {sidebarOpen && (
          <aside className={classes.sidebar}>
            {renderGroup("Задача", taskItems)}
            {renderGroup("Программы", programItems)}
            {renderGroup("Выпуск", releaseItems)}
          </aside>
        )}
        <div className={classes.workspace}>{children}</div>
      </div>

      {canDelete && (
        <DeleteProblemModal
          opened={deleteOpened}
          onClose={() => setDeleteOpened(false)}
          problem={{id: problemId, title: d?.title || problemTitle}}
          onSubmit={deleteProblem}
        />
      )}
    </div>
  );
};
