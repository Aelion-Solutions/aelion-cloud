import "../lib/aelion.tsp";

using Aelion;

@Aelion.section("TAGS")
@Aelion.table("tags")
model Tags {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.unique
  name: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  color: string;

  @Aelion.pgType("text")
  description?: string;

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

@Aelion.table("server_tags")
@Aelion.tableUnique("server_id", "tag_id")
@Aelion.index("server_tags_tag_idx", "tag_id")
model ServerTags {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.fk("servers", "id", "CASCADE")
  server_id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.fk("tags", "id", "CASCADE")
  tag_id: string;
}

@Aelion.table("group_tags")
@Aelion.tableUnique("group_id", "tag_id")
@Aelion.index("group_tags_tag_idx", "tag_id")
model GroupTags {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.fk("server_groups", "id", "CASCADE")
  group_id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.fk("tags", "id", "CASCADE")
  tag_id: string;
}
