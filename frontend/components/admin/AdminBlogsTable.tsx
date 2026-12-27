import {ActionIcon, Avatar, Badge, Box, Group, Table, Text} from "@mantine/core";
import {IconEdit, IconTrash} from "@tabler/icons-react";
import {useState} from "react";
import {useNavigate} from "react-router-dom";

import classes from "@/components/shared/DataTable.module.css";
import {DeleteConfirmationModal} from "@/components/shared/DeleteConfirmationModal";
import {TruncatedWithCopy} from '@/components/shared/TruncatedWithCopy';
import {formatDate} from "@/lib/lib";

import type {PostModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type AdminBlogsTableProps = {
  posts: PostModel[];
  onDeletePost: (postId: string) => Promise<void>;
  onEditPost: (post: PostModel) => void;
};

export const AdminBlogsTable = ({posts, onDeletePost, onEditPost}: AdminBlogsTableProps): ReactNode => {
  const navigate = useNavigate();
  const [deleteModalOpened, setDeleteModalOpened] = useState(false);
  const [postToDelete, setPostToDelete] = useState<PostModel | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  const handleRowClick = (postId: string) => {
    navigate(`/blog/${postId}`);
  };

  const handleEditClick = (e: React.MouseEvent, post: PostModel) => {
    e.stopPropagation();
    onEditPost(post);
  };

  const handleAuthorClick = (e: React.MouseEvent, authorUsername: string) => {
    e.stopPropagation();
    if (authorUsername) {
      navigate(`/@${authorUsername}`);
    }
  };

  const handleDeleteClick = (e: React.MouseEvent, post: PostModel) => {
    e.stopPropagation();
    setPostToDelete(post);
    setDeleteModalOpened(true);
  };

  const handleDeleteConfirm = async () => {
    if (!postToDelete) {
      return;
    }

    setDeletingId(postToDelete.id);
    try {
      await onDeletePost(postToDelete.id);
    } finally {
      setDeletingId(null);
      setPostToDelete(null);
    }
  };

  return (
    <>
      <Box className={classes.tableContainer}>
        <Table className={classes.table} verticalSpacing="xs">
          <Table.Thead className={classes.thead}>
            <Table.Tr>
              <Table.Th style={{width: "5%"}} />
              <Table.Th style={{width: "30%"}}>Название</Table.Th>
              <Table.Th style={{width: "12%"}}>ID</Table.Th>
              <Table.Th style={{width: "15%"}}>Автор</Table.Th>
              <Table.Th style={{width: "12%"}}>Создан</Table.Th>
              <Table.Th style={{width: "12%"}}>Обновлён</Table.Th>
              <Table.Th style={{width: "10%"}}>Действия</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody className={`${classes.tbody} ${classes.tbodyClickable}`}>
            {posts.map((post) => {
              return (
                <Table.Tr
                  key={post.id}
                  onClick={() => handleRowClick(post.id)}
                >
                  <Table.Td>
                    <Avatar
                      src={post.preview_image_id ? `/api/posts/${post.id}/image` : undefined}
                      size={32}
                      radius="sm"
                    />
                  </Table.Td>
                  <Table.Td>
                    <Text className={classes.titleCell} lineClamp={1}>
                      {post.title}
                    </Text>
                  </Table.Td>
                  <Table.Td>
                    <TruncatedWithCopy value={post.id} />
                  </Table.Td>
                  <Table.Td>
                    <Badge
                      variant="light"
                      color="blue"
                      tt="none"
                      size="sm"
                      className={classes.authorBadge}
                      onClick={(e) => handleAuthorClick(e, post.author_username)}
                    >
                      {post.author_username}
                    </Badge>
                  </Table.Td>
                  <Table.Td>
                    <Text className={classes.dateCell}>
                      {formatDate(post.created_at)}
                    </Text>
                  </Table.Td>
                  <Table.Td>
                    <Text className={classes.dateCell}>
                      {formatDate(post.updated_at)}
                    </Text>
                  </Table.Td>
                  <Table.Td className={classes.actionsCell}>
                    <Group gap="xs" wrap="nowrap">
                      <ActionIcon
                        color="blue"
                        variant="subtle"
                        onClick={(e) => handleEditClick(e, post)}
                      >
                        <IconEdit size={16} />
                      </ActionIcon>
                      <ActionIcon
                        color="red"
                        variant="subtle"
                        onClick={(e) => handleDeleteClick(e, post)}
                        loading={deletingId === post.id}
                      >
                        <IconTrash size={16} />
                      </ActionIcon>
                    </Group>
                  </Table.Td>
                </Table.Tr>
              );
            })}
          </Table.Tbody>
        </Table>
      </Box>

      {postToDelete && (
        <DeleteConfirmationModal
          opened={deleteModalOpened}
          onClose={() => {
            setDeleteModalOpened(false);
            setPostToDelete(null);
          }}
          title="Удалить пост"
          label="Пост"
          name={postToDelete.title}
          warning="Пост будет удалён безвозвратно."
          onSubmit={handleDeleteConfirm}
        />
      )}
    </>
  );
};
