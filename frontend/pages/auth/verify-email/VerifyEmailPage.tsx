import {Alert, Button, Group, Loader, Stack, Text, ThemeIcon, Title} from "@mantine/core";
import {IconAlertCircle, IconCheck} from "@tabler/icons-react";
import {useEffect, useState, type ReactNode} from "react";
import {useSearchParams, Link} from "react-router-dom";

import {useSession} from "@/contexts/SessionContext";
import {http} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

const VerifyEmailPage = (): ReactNode => {
  const [searchParams] = useSearchParams();
  const token = searchParams.get("token") || "";
  const {setUser} = useSession();

  const [loading, setLoading] = useState(true);
  const [success, setSuccess] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!token) {
      setError("Токен подтверждения отсутствует в ссылке.");
      setLoading(false);
      return;
    }

    let isMounted = true;

    const verify = async () => {
      try {
        const {data, error: err} = await http.POST("/auth/verify-email", {
          body: {token},
        });

        if (!isMounted) {
          return;
        }

        if (!err && data) {
          if (data.user) {
            setUser(data.user);
          }
          setSuccess(true);
        } else {
          setError(problemMessage(err, "Недействительная или устаревшая ссылка подтверждения."));
        }
      } catch {
        if (isMounted) {
          setError("Не удалось подключиться к серверу");
        }
      } finally {
        if (isMounted) {
          setLoading(false);
        }
      }
    };

    verify();

    return () => {
      isMounted = false;
    };
  }, [token, setUser]);

  const renderContent = (): ReactNode => {
    if (loading) {
      return (
        <Stack align="center" gap="md" py="xl">
          <Loader size="lg" />
          <Text fz={15} c="dimmed">
            Подтверждаем ваш адрес электронной почты...
          </Text>
        </Stack>
      );
    }

    if (success) {
      return (
        <Stack align="center" gap="md" ta="center">
          <ThemeIcon size={64} radius="xl" color="green" variant="light">
            <IconCheck size={36} />
          </ThemeIcon>

          <Title order={2} fz={22}>
            Почта успешно подтверждена!
          </Title>

          <Text c="dimmed" fz={15}>
            Ваша учетная запись активирована. Добро пожаловать на платформу Gate.
          </Text>

          <Button component={Link} to="/" variant="filled" size="sm" mt="md">
            Перейти на главную
          </Button>
        </Stack>
      );
    }

    return (
      <Stack align="center" gap="md" ta="center">
        <ThemeIcon size={64} radius="xl" color="red" variant="light">
          <IconAlertCircle size={36} />
        </ThemeIcon>

        <Title order={2} fz={22}>
          Не удалось подтвердить почту
        </Title>

        {error && (
          <Alert
            icon={<IconAlertCircle size={18} />}
            color="red"
            title="Ошибка верификации"
            radius="md"
            w="100%"
            ta="left"
          >
            {error}
          </Alert>
        )}

        <Group justify="center" mt="md" gap="sm">
          <Button component={Link} to="/auth/login" variant="outline" size="sm">
            Перейти ко входу
          </Button>
          <Button component={Link} to="/auth/registration" variant="filled" size="sm">
            Зарегистрироваться
          </Button>
        </Group>
      </Stack>
    );
  };

  return (
    <>
      <title>Подтверждение email</title>
      {renderContent()}
    </>
  );
};

export default VerifyEmailPage;
