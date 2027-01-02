import {lazy, Suspense} from "react";
import {createRoutesFromElements, Route, Outlet, ScrollRestoration} from "react-router-dom";

import {isUserProfileSlug, OrganizationOrProfile, slugRouteLoader} from "@/app/SlugRoute";
import {QueryState} from "@/components/shared/QueryState";
import {RouteError} from "@/components/shared/RouteError";
import NotFound from "@/pages/NotFoundPage";

import type {ReactNode} from "react";

const ProblemPage = lazy(() => import("@/pages/problems/ProblemPage"));

const App = (): ReactNode => {
  return (
    <>
      <ScrollRestoration />
      <Suspense fallback={<QueryState />}>
        <Outlet />
      </Suspense>
    </>
  );
};

export const appRoutes = createRoutesFromElements(
  <Route element={<App />} errorElement={<RouteError />} hydrateFallbackElement={<QueryState />}>
    <Route path="/blog/:id" lazy={async () => {
      const page = await import("@/pages/blog/post/BlogPostPage");
      return {Component: page.default, loader: page.loader};
    }} />
    <Route path="/blog" lazy={async () => {
      const page = await import("@/pages/blog/BlogPage");
      return {Component: page.default};
    }} />
    <Route path="/join/:token" lazy={async () => {
      const page = await import("@/pages/join/JoinPage");
      return {Component: page.default};
    }} />
    <Route path="/notifications" lazy={async () => {
      const page = await import("@/pages/notifications/NotificationsPage");
      return {Component: page.default, loader: page.loader};
    }} />
    <Route path="/orgs" lazy={async () => {
      const page = await import("@/pages/orgs/OrgsPage");
      return {Component: page.default, loader: page.loader};
    }} />
    <Route path="/" lazy={async () => {
      const page = await import("@/pages/home/HomePage");
      return {Component: page.default};
    }} />
    <Route path="/settings" lazy={async () => {
      const page = await import("@/pages/settings/SettingsPage");
      return {Component: page.default, loader: page.loader};
    }} />
    <Route path="/submissions/:submission_id" lazy={async () => {
      const page = await import("@/pages/submissions/SubmissionPage");
      return {Component: page.default, loader: page.loader};
    }} />
    <Route path="/user/:username/*" element={<NotFound />} />
    <Route path="/user" element={<NotFound />} />
    <Route path="/admin" lazy={async () => ({Component: (await import("@/pages/admin/AdminLayout")).default})}>
      <Route path="blogs" lazy={async () => {
        const page = await import("@/pages/admin/blogs/BlogsPage");
        return {Component: page.default};
      }} />
      <Route path="contests" lazy={async () => {
        const page = await import("@/pages/admin/contests/ContestsPage");
        return {Component: page.default};
      }} />
      <Route path="orgs" lazy={async () => {
        const page = await import("@/pages/admin/orgs/OrgsPage");
        return {Component: page.default};
      }} />
      <Route index lazy={async () => {
        const page = await import("@/pages/admin/AdminPage");
        return {Component: page.default};
      }} />
      <Route path="problems" lazy={async () => {
        const page = await import("@/pages/admin/problems/ProblemsPage");
        return {Component: page.default};
      }} />
      <Route path="submissions" lazy={async () => {
        const page = await import("@/pages/admin/submissions/SubmissionsPage");
        return {Component: page.default};
      }} />
      <Route path="users/:username" lazy={async () => {
        const page = await import("@/pages/admin/users/detail/AdminUserPage");
        return {Component: page.default, loader: page.loader};
      }} />
      <Route path="users" lazy={async () => {
        const page = await import("@/pages/admin/users/UsersPage");
        return {Component: page.default};
      }} />
    </Route>
    <Route path="/auth" lazy={async () => ({Component: (await import("@/pages/auth/AuthLayout")).default})}>
      <Route path="confirm-email-change" lazy={async () => {
        const page = await import("@/pages/auth/confirm-email-change/ConfirmEmailChangePage");
        return {Component: page.default};
      }} />
      <Route path="forgot-password" lazy={async () => {
        const page = await import("@/pages/auth/forgot-password/ForgotPasswordPage");
        return {Component: page.default};
      }} />
      <Route path="login" lazy={async () => {
        const page = await import("@/pages/auth/login/LoginPage");
        return {Component: page.default};
      }} />
      <Route path="registration" lazy={async () => {
        const page = await import("@/pages/auth/registration/RegistrationPage");
        return {Component: page.default};
      }} />
      <Route path="reset-password" lazy={async () => {
        const page = await import("@/pages/auth/reset-password/ResetPasswordPage");
        return {Component: page.default};
      }} />
      <Route path="verify-email" lazy={async () => {
        const page = await import("@/pages/auth/verify-email/VerifyEmailPage");
        return {Component: page.default};
      }} />
    </Route>
    <Route path="/:slug" element={<OrganizationOrProfile />} loader={slugRouteLoader}>
      <Route lazy={async () => ({Component: (await import("@/pages/orgs/OrganizationLayout")).default})}>
        <Route path="members" lazy={async () => {
          const page = await import("@/pages/orgs/members/MembersPage");
          return {Component: page.default, loader: page.loader};
        }} />
        <Route index lazy={async () => {
          const page = await import("@/pages/orgs/OrganizationPage");
          return {
            Component: page.default,
            loader: (args) => isUserProfileSlug(args.params.slug) ? null : page.loader(args),
          };
        }} />
        <Route path="problems" lazy={async () => {
          const page = await import("@/pages/orgs/problems/ProblemsPage");
          return {Component: page.default, loader: page.loader};
        }} />
        <Route path="problems/new" lazy={async () => ({Component: (await import("@/pages/problems/new/NewProblemPage")).default})} />
        <Route path="settings" lazy={async () => {
          const page = await import("@/pages/orgs/settings/SettingsPage");
          return {Component: page.default, loader: page.loader};
        }} />
        <Route path="teams/:team_id" lazy={async () => {
          const page = await import("@/pages/orgs/teams/detail/TeamPage");
          return {Component: page.default, loader: page.loader};
        }} />
        <Route path="teams" lazy={async () => {
          const page = await import("@/pages/orgs/teams/TeamsPage");
          return {Component: page.default, loader: page.loader};
        }} />
      </Route>
      <Route path=":contestLogin" lazy={async () => ({Component: (await import("@/pages/contests/ContestLayout")).default})}>
        <Route path=":letter" lazy={async () => {
          const page = await import("@/pages/contests/task/TaskPage");
          return {Component: page.default};
        }} />
        <Route path="drafts" lazy={async () => {
          const page = await import("@/pages/contests/drafts/DraftsPage");
          return {Component: page.default, loader: page.loader};
        }} />
        <Route path="messages" lazy={async () => {
          const page = await import("@/pages/contests/messages/MessagesPage");
          return {Component: page.default, loader: page.loader};
        }} />
        <Route path="monitor" lazy={async () => {
          const page = await import("@/pages/contests/monitor/MonitorPage");
          return {Component: page.default};
        }} />
        <Route path="integrity" lazy={async () => {
          const page = await import("@/pages/contests/integrity/IntegrityPage");
          return {Component: page.default};
        }} />
        <Route path="mysubmissions" lazy={async () => {
          const page = await import("@/pages/contests/mysubmissions/MysubmissionsPage");
          return {Component: page.default, loader: page.loader};
        }} />
        <Route index lazy={async () => {
          const page = await import("@/pages/contests/ContestPage");
          return {Component: page.default};
        }} />
        <Route path="settings" lazy={async () => {
          const page = await import("@/pages/contests/settings/SettingsPage");
          return {Component: page.default, loader: page.loader};
        }} />
        <Route path="submissions" lazy={async () => {
          const page = await import("@/pages/contests/submissions/SubmissionsPage");
          return {Component: page.default, loader: page.loader};
        }} />
        <Route path="submit" lazy={async () => {
          const page = await import("@/pages/contests/submit/SubmitPage");
          return {Component: page.default};
        }} />
      </Route>
      <Route path="imports/:import_id" lazy={async () => ({Component: (await import("@/pages/imports/ImportPage")).default})} />
      <Route path="problems/:problem_id" lazy={async () => ({Component: (await import("@/pages/problems/ProblemLayout")).default})}>
        <Route path="access" element={<ProblemPage activeTab="access" title="Доступ" />} />
        <Route path="checkers" element={<ProblemPage activeTab="checkers" title="Чекер" />} />
        <Route path="generators" element={<ProblemPage activeTab="generators" title="Генератор" />} />
        <Route path="interactors" element={<ProblemPage activeTab="interactors" title="Интерактор" />} />
        <Route path="invocations" element={<ProblemPage activeTab="invocations" title="Запуски" />} />
        <Route path="lib" element={<ProblemPage activeTab="lib" title="Библиотека" />} />
        <Route path="media" element={<ProblemPage activeTab="media" title="Медиа" />} />
        <Route path="packages" element={<ProblemPage activeTab="packages" title="Пакеты" />} />
        <Route index element={<ProblemPage activeTab="general" title="Общее" />} />
        <Route path="solutions" element={<ProblemPage activeTab="solutions" title="Решения" />} />
        <Route path="statement" element={<ProblemPage activeTab="statement" title="Условие" />} />
        <Route path="tests" element={<ProblemPage activeTab="tests" title="Тесты" />} />
        <Route path="validators" element={<ProblemPage activeTab="validators" title="Валидатор" />} />
      </Route>
    </Route>
    <Route path="*" element={<NotFound />} />
  </Route>,
);
