import {Alert, Anchor, Button, Stack, Text, TextInput, ThemeIcon, Title} from "@mantine/core";
import {IconAlertCircle, IconMailForward} from "@tabler/icons-react";
import {useState, type ReactNode} from "react";
import {Link} from "react-router-dom";

import {http} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

const ForgotPasswordPage = (): ReactNode => {
  const [identifier, setIdentifier] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [submitted, setSubmitted] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setLoading(true);

    try {
      const {error: err} = await http.POST("/auth/forgot-password", {
        body: {identifier},
      });
      if (!err) {
        setSubmitted(true);
      } else {
        setError(problemMessage(err, "Ошибка при отправке запроса"));
      }
    } catch {
      setError("Не удалось подключиться к серверу");
    } finally {
      setLoading(false);
    }
  };

  return (
    <>
      <title>Восстановление пароля</title>
      {submitted ? (
        <Stack align="center" gap="md" ta="center">
          <ThemeIcon size={64} radius="xl" color="blue" variant="light">
            <IconMailForward size={36} />
          </ThemeIcon>

          <Title order={2} fz={22}>
            Проверьте почту
          </Title>

          <Text c="dimmed" fz={15}>
            Если аккаунт с указанным логином или email существует, мы отправили на него ссылку для
            восстановления пароля.
          </Text>

          <Text c="dimmed" fz={13}>
            Ссылка действительна в течение 1 часа.
          </Text>

          <Button component={Link} to="/auth/login" variant="filled" size="sm" mt="md">
            Вернуться ко входу
          </Button>
        </Stack>
      ) : (
        <>
          <Title order={2} ta="center" mb={12} fz={22}>
            Восстановление пароля
          </Title>

          <Text c="dimmed" ta="center" mb={24} fz={14}>
            Введите имя пользователя или email, указанный при регистрации, чтобы получить ссылку для
            сброса пароля.
          </Text>

          {error && (
            <Alert icon={<IconAlertCircle size={18} />} color="red" mb={20} title="Ошибка" radius="md">
              {error}
            </Alert>
          )}

          <form onSubmit={handleSubmit}>
            <Stack gap={16}>
              <TextInput
                label="Email или имя пользователя"
                placeholder="Введите email или имя пользователя"
                required
                size="md"
                radius="md"
                value={identifier}
                onChange={(e) => setIdentifier(e.currentTarget.value)}
              />

              <Button type="submit" fullWidth size="md" radius="md" loading={loading} mt={8}>
                Отправить ссылку для сброса
              </Button>
            </Stack>
          </form>

          <Text c="dimmed" ta="center" mt={24} fz={14}>
            Вспомнили пароль?{" "}
            <Anchor component={Link} to="/auth/login" fz={14} fw={600} underline="hover">
              Войти
            </Anchor>
          </Text>
        </>
      )}
    </>
  );
};

export default ForgotPasswordPage;
