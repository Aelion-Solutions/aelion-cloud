/** Organization tags (GitHub-style labels). Not node placement tags. */
export interface RestTag {
  id: string;
  name: string;
  /** Hex color, e.g. #d73a4a */
  color: string;
  description?: string;
  createdAt?: string;
  updatedAt?: string;
}

export interface RestCreateTagRequest {
  name: string;
  color: string;
  description?: string;
}

export interface RestUpdateTagRequest {
  name?: string;
  color?: string;
  description?: string;
}

export interface RestSetResourceTagsRequest {
  tagIds: string[];
}
