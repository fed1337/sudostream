import { extractApiErrorMessage } from "@/lib/api-error";
import { client } from "@/api/client";
import { catchAllUrl } from "@/api/catch-all-url";
import { postApiMetadataBulk } from "@/client";
import type {
  GetApiMetadataByPathErrors,
  GetApiMetadataByPathResponses,
  PatchApiMetadataByPathErrors,
  PatchApiMetadataByPathResponses,
  PostApiMetadataBulkData,
  SudoStreamInternalMetadataMetadataResponse,
  SudoStreamInternalMetadataVideoFields,
} from "@/client/types.gen";

export type MetadataResponse = SudoStreamInternalMetadataMetadataResponse;
export type VideoFields = SudoStreamInternalMetadataVideoFields;
export type TrackEdit = {
  index: number;
  title?: string;
  language?: string;
  default?: boolean;
  forced?: boolean;
};

export type PatchRequest = {
  target: "override" | "file" | "library";
  fields: Record<string, string | number | string[] | null>;
  tracks?: TrackEdit[];
};

export type BulkMetadataResult = {
  ok: string[];
  failed: { path: string; error: string }[];
};

export async function fetchMetadata(path: string): Promise<MetadataResponse> {
  const trimmed = path.replace(/^\/+/, "");
  const response = await client.get<GetApiMetadataByPathResponses, GetApiMetadataByPathErrors>({
    url: catchAllUrl("/api/metadata", trimmed),
  });

  if (response.error || !response.data) {
    throw new Error(extractApiErrorMessage(response.error) ?? "metadata fetch failed");
  }

  return response.data;
}

export async function patchMetadata(path: string, body: PatchRequest): Promise<MetadataResponse> {
  const trimmed = path.replace(/^\/+/, "");
  const response = await client.patch<
    PatchApiMetadataByPathResponses,
    PatchApiMetadataByPathErrors
  >({
    url: catchAllUrl("/api/metadata", trimmed),
    body,
  });

  if (response.error || !response.data) {
    throw new Error(extractApiErrorMessage(response.error) ?? "metadata patch failed");
  }

  return response.data;
}

export async function patchMetadataBulk(
  paths: string[],
  patch: PatchRequest,
): Promise<BulkMetadataResult> {
  const response = await postApiMetadataBulk({
    body: {
      paths,
      patch: patch as unknown as PostApiMetadataBulkData["body"]["patch"],
    },
  });
  if (response.error || !response.data) {
    throw new Error(extractApiErrorMessage(response.error) ?? "metadata patch failed");
  }

  return {
    ok: response.data.ok ?? [],
    failed: (response.data.failed ?? []).flatMap((item) =>
      item.path && item.error ? [{ path: item.path, error: item.error }] : [],
    ),
  };
}
