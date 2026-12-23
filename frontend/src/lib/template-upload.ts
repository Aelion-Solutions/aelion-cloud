import { api } from '@/lib/api'
import type { ApiResponse } from '@aelion/shared'
import type { CollectedUploadFile } from '@/lib/collect-dropped-files'

const UPLOAD_BATCH_SIZE = 100
const UPLOAD_TIMEOUT_MS = 10 * 60 * 1000

export interface TemplateUploadProgress {
  uploadedFiles: number
  totalFiles: number
  percent: number
}

export interface TemplateUploadResult {
  uploadedCount: number
}

function resolveTargetPath(
  selectedPath: string | null,
  files: Array<{ path: string; isDirectory?: boolean }>,
): string {
  if (!selectedPath) {
    return ''
  }

  const selectedNode = files.find((file) => file.path === selectedPath)
  if (!selectedNode) {
    return selectedPath
  }

  if (selectedNode.isDirectory) {
    return selectedPath
  }

  const slashIndex = selectedPath.lastIndexOf('/')
  return slashIndex >= 0 ? selectedPath.substring(0, slashIndex) : ''
}

async function uploadBatch(
  templateId: string,
  batch: CollectedUploadFile[],
  targetPath: string,
  onBatchProgress?: (loaded: number, total: number) => void,
): Promise<number> {
  const formData = new FormData()

  if (targetPath) {
    formData.append('targetPath', targetPath)
  }

  const relativePaths = batch.map((entry) => entry.relativePath)
  formData.append('relativePaths', JSON.stringify(relativePaths))

  for (const entry of batch) {
    formData.append('files', entry.file, entry.file.name)
  }

  const response = await api.post<ApiResponse<TemplateUploadResult>>(
    `/api/templates/${templateId}/files`,
    formData,
    {
      timeout: UPLOAD_TIMEOUT_MS,
      onUploadProgress: (progressEvent) => {
        if (!onBatchProgress || !progressEvent.total) {
          return
        }
        onBatchProgress(progressEvent.loaded, progressEvent.total)
      },
    },
  )

  return response.data.data?.uploadedCount ?? batch.length
}

export async function uploadTemplateFiles(
  templateId: string,
  entries: CollectedUploadFile[],
  options: {
    selectedPath?: string | null
    existingFiles?: Array<{ path: string; isDirectory?: boolean }>
    onProgress?: (progress: TemplateUploadProgress) => void
  } = {},
): Promise<TemplateUploadResult> {
  if (entries.length === 0) {
    throw new Error('No files selected for upload')
  }

  const targetPath = resolveTargetPath(options.selectedPath ?? null, options.existingFiles ?? [])
  let uploadedCount = 0
  const totalFiles = entries.length

  for (let offset = 0; offset < entries.length; offset += UPLOAD_BATCH_SIZE) {
    const batch = entries.slice(offset, offset + UPLOAD_BATCH_SIZE)
    const batchBase = offset

    const batchUploaded = await uploadBatch(templateId, batch, targetPath, (loaded, total) => {
      const batchFraction = total > 0 ? loaded / total : 0
      const completedInBatch = Math.floor(batchFraction * batch.length)
      const currentUploaded = batchBase + completedInBatch
      options.onProgress?.({
        uploadedFiles: currentUploaded,
        totalFiles,
        percent: Math.min(99, Math.round((currentUploaded / totalFiles) * 100)),
      })
    })

    uploadedCount += batchUploaded
    options.onProgress?.({
      uploadedFiles: Math.min(batchBase + batch.length, totalFiles),
      totalFiles,
      percent: Math.min(99, Math.round(((batchBase + batch.length) / totalFiles) * 100)),
    })
  }

  options.onProgress?.({
    uploadedFiles: totalFiles,
    totalFiles,
    percent: 100,
  })

  return { uploadedCount }
}
