import { extractApiErrorMessage } from "@/lib/api-error";
import { client } from "@/api/client";
import { catchAllUrl } from "@/api/catch-all-url";
import type {
  GetApiMetadataByPathErrors,
  GetApiMetadataByPathResponses,
  PatchApiMetadataByPathErrors,
  PatchApiMetadataByPathResponses,
  SudoStreamInternalMetadataMetadataResponse,
  SudoStreamInternalMetadataVideoFields,
} from "@/client/types.gen";

export type MetadataResponse = SudoStreamInternalMetadataMetadataResponse;
export type VideoFields = SudoStreamInternalMetadataVideoFields;
export type PatchRequest = {
  target: "override" | "file" | "library";
  fields: Record<string, string | number | string[] | null>;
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
