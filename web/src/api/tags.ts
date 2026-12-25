import type { PortfolioTagTarget, Tag } from "../types"
import { request } from "./client"

export async function fetchTags(): Promise<Tag[]> {
  return request<Tag[]>("/api/tags")
}

export async function createTag(payload: {
  name: string
  groupName?: string
  color?: string
  sortOrder?: number
}): Promise<Tag> {
  return request<Tag>("/api/tags", {
    method: "POST",
    body: JSON.stringify(payload),
  })
}

export async function updateTag(
  id: string,
  updates: {
    name?: string
    groupName?: string
    color?: string
    sortOrder?: number
  }
): Promise<Tag> {
  return request<Tag>(`/api/tags/${id}`, {
    method: "PATCH",
    body: JSON.stringify(updates),
  })
}

export async function deleteTag(id: string): Promise<void> {
  await request<{ success: boolean }>(`/api/tags/${id}`, {
    method: "DELETE",
  })
}

export async function setHoldingTags(
  pid: string,
  holdingId: string,
  tagIds: string[]
): Promise<{ holdingId: string; tags: Tag[] }> {
  return request<{ holdingId: string; tags: Tag[] }>(
    `/api/portfolios/${pid}/holdings/${holdingId}/tags`,
    {
      method: "PUT",
      body: JSON.stringify({ tagIds }),
    }
  )
}

export async function fetchPortfolioTagTargets(pid: string): Promise<PortfolioTagTarget[]> {
  return request<PortfolioTagTarget[]>(`/api/portfolios/${pid}/tag-targets`)
}

export async function savePortfolioTagTargets(
  pid: string,
  targets: { tagId: string; targetPct: number | string }[]
): Promise<PortfolioTagTarget[]> {
  return request<PortfolioTagTarget[]>(`/api/portfolios/${pid}/tag-targets`, {
    method: "PUT",
    body: JSON.stringify({ targets }),
  })
}
