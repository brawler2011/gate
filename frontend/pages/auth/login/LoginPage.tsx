import {Alert, Anchor, Button, Group, PasswordInput, Stack, Text, TextInput, Title} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {IconAlertCircle, IconCheck} from "@tabler/icons-react";
import {useState, type ReactNode} from "react";
import {useNavigate, useSearchParams, Link} from "react-router-dom";

import {useSession} from "@/contexts/SessionContext";
import {http} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";
import {registrationPath} from "@/lib/routes";

const LoginPage = (): ReactNode => {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const returnTo = searchParams.get("return_to") || "/";
  const {setUser} = useSession();

  const [identifier, setIdentifier] = useState("");
  const [password, setPassword] = useState("");
  const [setup, setSetup] = useState(false);
  const [newPassword, setNewPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [email, setEmail] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [isUnverified, setIsUnverified] = useState(false);
  const [resendLoading, setResendLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setIsUnverified(false);
    if (setup && (newPassword !== confirm || newPassword === password)) {
      setError(newPassword !== confirm ? "Пароли не совпадают" : "Новый пароль должен отличаться от выданного");
      return;
    }
    setLoading(true);

    try {
      const {data, error: err} = setup ? await http.POST("/auth/complete-setup", {
        body: {identifier, current_password: password, new_password: newPassword, email: email.trim() || undefined},
      }) : await http.POST("/auth/login", {
        body: {identifier, password},
      });
      if (!err && data) {
        setUser(data.user);
        navigate(returnTo);
      } else {
        if (err?.code === "password_change_required") {
          setSetup(true);
          return;
        }
        const msg = err?.code === "unauthenticated" ? "Неверный логин или пароль" : problemMessage(err, "Не удалось войти");
        if (err?.code === "email_not_verified") {
          setIsUnverified(true);
          setError("Почта для этого аккаунта ещё не подтверждена. Пожалуйста, проверьте ваш почтовый ящик.");
        } else {
          setError(msg);
        }
      }
    } catch {
      setError("Не удалось подключиться к серверу");
    } finally {
      setLoading(false);
    }
  };

  const handleResend = async () => {
    if (!identifier) {
      return;
    }
    setResendLoading(true);
    try {
      const {error: err} = await http.POST("/auth/resend-verification", {
        body: {identifier},
      });
      if (!err) {
        notifications.show({
          title: "Письмо отправлено",
          message: "Ссылка для подтверждения отправлена на ваш email",
          color: "green",
          icon: <IconCheck size={18} />,
        });
      } else {
        notifications.show({
          title: "Ошибка",
          message: problemMessage(err, "Не удалось отправить письмо"),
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
    <>
      <title>Вход</title>
      <Title order={2} ta="center" mb={24} fz={22}>
        {setup ? "Первый вход" : "Вход в аккаунт"}
      </Title>

      {error && (
        <Alert
          icon={<IconAlertCircle size={18} />}
          color="red"
          mb={20}
          title="Не удалось войти"
          radius="md"
        >
          <Text fz={14}>{error}</Text>
          {isUnverified && (
            <Button
              size="xs"
              variant="white"
              color="red"
              mt="xs"
              loading={resendLoading}
              onClick={handleResend}
            >
              Отправить письмо для подтверждения повторно
            </Button>
          )}
        </Alert>
      )}

      <form onSubmit={handleSubmit}>
        <Stack gap={16}>
          {setup ? (
            <>
              <Text>Придумайте новый пароль для @{identifier}.</Text>
              <PasswordInput required autoComplete="new-password" label="Новый пароль" description="Не менее 8 символов" minLength={8}
                value={newPassword} onChange={(e) => setNewPassword(e.currentTarget.value)} />
              <PasswordInput required autoComplete="new-password" label="Повторите пароль"
                value={confirm} onChange={(e) => setConfirm(e.currentTarget.value)} />
              <TextInput type="email" label="Почта (необязательно)" description="Подтвердите адрес по ссылке из письма, чтобы восстанавливать пароль."
                value={email} onChange={(e) => setEmail(e.currentTarget.value)} />
              <Button variant="subtle" disabled={loading} onClick={() => {
                setSetup(false);
                setPassword("");
                setNewPassword("");
                setConfirm("");
                setEmail("");
                setError(null);
              }}>Назад</Button>
            </>
          ) : (
            <>
              <TextInput
                label="Email или имя пользователя"
                placeholder="Введите email или имя пользователя"
                required
                size="md"
                radius="md"
                value={identifier}
                onChange={(e) => setIdentifier(e.currentTarget.value)}
              />

              <div>
                <PasswordInput
                  label="Пароль"
                  placeholder="Введите пароль"
                  required
                  size="md"
                  radius="md"
                  value={password}
                  onChange={(e) => setPassword(e.currentTarget.value)}
                />
                <Group justify="flex-end" mt={6}>
                  <Anchor component={Link} to="/auth/forgot-password" fz={13} c="dimmed" underline="hover">
                    Забыли пароль?
                  </Anchor>
                </Group>
              </div>
            </>
          )}
          <Button type="submit" fullWidth size="md" radius="md" loading={loading} mt={8}>
            {setup ? "Сохранить и войти" : "Войти"}
          </Button>
        </Stack>
      </form>

      <Text c="dimmed" ta="center" mt={24} fz={14}>
        Ещё нет аккаунта?{" "}
        <Anchor
          component={Link}
          to={registrationPath(returnTo)}
          fz={14}
          fw={600}
          underline="hover"
        >
          Зарегистрироваться
        </Anchor>
      </Text>
    </>
  );
};

export default LoginPage;
