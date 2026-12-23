import "../lib/aelion.tsp";

using Aelion;

@Aelion.section("SFTP")
@Aelion.table("user_sftp_credentials")
model UserSftpCredentials {
  @Aelion.pk
  @Aelion.pgType("text")
  @Aelion.fk("users", "id", "CASCADE")
  user_id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  password_hash: string;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("true")
  enabled: boolean;

  @Aelion.pgType("timestamptz")
  last_used_at?: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  created_at: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  @Aelion.updatedAt
  updated_at: string;
}

@Aelion.table("user_sftp_node_accounts")
@Aelion.tableUnique("user_id", "node_id")
@Aelion.tableUnique("node_id", "username")
@Aelion.index("user_sftp_node_accounts_user_idx", "user_id")
@Aelion.index("user_sftp_node_accounts_node_idx", "node_id")
model UserSftpNodeAccounts {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.fk("users", "id", "CASCADE")
  user_id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.fk("nodes", "id", "CASCADE")
  node_id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  username: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  created_at: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  @Aelion.updatedAt
  updated_at: string;
}
