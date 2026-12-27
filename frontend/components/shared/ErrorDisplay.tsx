import {Container, Title, Text, Button, Stack, Paper, Code, Group} from "@mantine/core";
import {useLocation, Link} from "react-router-dom";

import {loginPath} from "@/lib/routes";

import type {ReactNode} from "react";

type Props = {
  error: {status: number; request_id?: string};
};

const getErrorDisplay = (status: number): { title: string; description: string } => {
  switch (status) {
    case 401:
      return {
        title: "Требуется авторизация",
        description: "Войдите в систему для доступа к этой странице",
      };
    case 403:
      return {
        title: "Доступ запрещён",
        description: "У вас нет прав для просмотра этой страницы",
      };
    case 404:
      return {
        title: "Не найдено",
        description: "Запрашиваемая страница не существует",
      };
    case 500:
      return {
        title: "Ошибка сервера",
        description: "Внутренняя ошибка сервера. Попробуйте позже",
      };
    default:
      return {
        title: "Произошла ошибка",
        description: "При обработке запроса произошла ошибка",
      };
  }
};

export const ErrorDisplay = ({error}: Props): ReactNode => {
  const display = getErrorDisplay(error.status);
  const {pathname} = useLocation();

  return (
    <Container size="sm" py="xl">
      <Paper p="xl" radius="md" withBorder>
        <Stack align="center" gap="lg">
          <Title order={1}>{display.title}</Title>

          <Text c="dimmed" ta="center">
            {display.description}
          </Text>

          {error.request_id && (
            <Code style={{fontSize: "0.75rem"}}>{error.request_id}</Code>
          )}

          <Group>
            {error.status === 401 ? (
              <Link to={loginPath(pathname)} style={{textDecoration: 'none'}}>
                <Button variant="filled">
                  Войти
                </Button>
              </Link>
            ) : (
              <Button onClick={() => window.location.reload()} variant="filled">
                Обновить страницу
              </Button>
            )}
            <Link to="/" style={{textDecoration: 'none'}}>
              <Button variant="light">
                На главную
              </Button>
            </Link>
          </Group>
        </Stack>
      </Paper>
    </Container>
  );
};
