"use client";

import {Button, Center, Container, Group, Skeleton, Stack, Text, Title} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {IconPlus} from "@tabler/icons-react";
import {useQuery} from "@tanstack/react-query";
import {useState} from "react";

import {RoutePagination} from '@/components/shared/Pagination';
import {StatusMessage} from '@/components/shared/StatusMessage';
import {api, unwrap} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import {AdminBlogsSearchInput} from "./AdminBlogsSearchInput";
import {AdminBlogsTable} from "./AdminBlogsTable";
import {BlogPostForm} from "./BlogPostForm";

import type {PostModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type AdminBlogsContentProps = {
  page: number;
  search?: string;
};

export const AdminBlogsContent = ({page, search}: AdminBlogsContentProps): ReactNode => {
  const [statusMessage, setStatusMessage] = useState<{
    type: "success" | "error";
    message: string;
  } | null>(null);

  const [formOpened, setFormOpened] = useState(false);
  const [editingPost, setEditingPost] = useState<PostModel | null>(null);
  const [_submitting, setSubmitting] = useState(false);

  const {data, error, refetch: mutate, isLoading} = useQuery({
    queryKey: ["admin-blogs", page, search],
    queryFn: () =>
      unwrap(
        api.GET("/posts", {
          params: {query: {page, pageSize: 10}},
        }),
      ),
  });

  const posts = data?.posts || [];
  const pagination = data?.pagination || {page_size: 50, total_items: 0, total_pages: 0, page: page};

  const handleCreatePost = () => {
    setEditingPost(null);
    setFormOpened(true);
  };

  const handleEditPost = (post: PostModel) => {
    setEditingPost(post);
    setFormOpened(true);
  };

  const handleFormSubmit = async (data: {
    title: string;
    description: string;
    text: string;
    preview_image?: File | null;
  }) => {
    setSubmitting(true);
    const formData = data as unknown as Record<string, unknown>;
    try {
      if (editingPost) {
        const {error: err} = await api.PATCH("/posts/{id}", {
          params: {path: {id: editingPost.id || ""}},
          body: formData as never,
        });
        if (err) {
          notifications.show({
            title: "Ошибка",
            message: problemMessage(err, "Не удалось обновить пост"),
            color: "red",
          });
          return;
        }
        notifications.show({
          title: "Успех",
          message: "Пост успешно обновлён",
          color: "green",
        });
      } else {
        const {error: err} = await api.POST("/posts", {
          body: formData as never,
        });
        if (err) {
          notifications.show({
            title: "Ошибка",
            message: problemMessage(err, "Не удалось создать пост"),
            color: "red",
          });
          return;
        }
        notifications.show({
          title: "Успех",
          message: "Пост успешно создан",
          color: "green",
        });
      }
      setFormOpened(false);
      setEditingPost(null);
      mutate();
    } catch {
      notifications.show({
        title: "Ошибка",
        message: "Произошла непредвиденная ошибка",
        color: "red",
      });
    } finally {
      setSubmitting(false);
    }
  };

  const handleDeletePost = async (postId: string) => {
    const {error: err} = await api.DELETE("/posts/{id}", {
      params: {path: {id: postId}},
    });

    if (err) {
      console.error("Error deleting post:", err);
      notifications.show({
        title: "Ошибка",
        message: problemMessage(err, "Не удалось удалить пост"),
        color: "red",
      });
      throw new Error(problemMessage(err));
    }

    setStatusMessage({
      type: "success",
      message: "Пост успешно удалён",
    });
    mutate();
  };

  if (error) {
    return (
      <Container size="xl" pb="md">
        <Center>
          <Stack align="center">
            <Title order={2}>Ошибка при загрузке постов</Title>
            <Text c="dimmed">Не удалось загрузить посты</Text>
          </Stack>
        </Center>
      </Container>
    );
  }

  const totalPages = pagination.total_pages || 1;
  const queryParams: Record<string, string | number | undefined> = {};
  if (search) {
    queryParams.search = search;
  }

  return (
    <Container size="xl" pb="md">
      <Stack gap="md">
        <Group justify="space-between" align="center" gap="md" wrap="wrap">
          <AdminBlogsSearchInput />
          <Button
            leftSection={<IconPlus size={16} />}
            onClick={handleCreatePost}
          >
            Создать пост
          </Button>
        </Group>

        {isLoading && (
          <Stack gap="sm">
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
          </Stack>
        )}
        {!isLoading && posts.length === 0 && (
          <Center py="xl">
            <Stack align="center" gap="md">
              <Text c="dimmed">Посты не найдены</Text>
              <Button
                variant="light"
                leftSection={<IconPlus size={16} />}
                onClick={handleCreatePost}
              >
                Создать первый пост
              </Button>
            </Stack>
          </Center>
        )}
        {!isLoading && posts.length > 0 && (
          <>
            <AdminBlogsTable
              posts={posts}
              onDeletePost={handleDeletePost}
              onEditPost={handleEditPost}
            />
            {totalPages > 1 && (
              <Stack align="center" gap="md">
                <RoutePagination
                  pagination={pagination}
                  baseUrl="/admin/blogs"
                  queryParams={queryParams}
                />
              </Stack>
            )}
          </>
        )}
      </Stack>

      <BlogPostForm
        opened={formOpened}
        onClose={() => {
          setFormOpened(false);
          setEditingPost(null);
        }}
        post={editingPost}
        onSubmit={handleFormSubmit}
      />

      <StatusMessage
        type={statusMessage?.type || "success"}
        message={statusMessage?.message || ""}
        opened={!!statusMessage}
        onClose={() => setStatusMessage(null)}
      />
    </Container>
  );
};
