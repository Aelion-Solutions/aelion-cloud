export interface CollectedUploadFile {
  file: File
  relativePath: string
}

function normalizeRelativePath(relativePath: string): string {
  return relativePath.replace(/\\/g, '/').replace(/^\/+/, '')
}

function readDirectoryEntries(reader: FileSystemDirectoryReader): Promise<FileSystemEntry[]> {
  return new Promise((resolve, reject) => {
    const entries: FileSystemEntry[] = []

    const readBatch = () => {
      reader.readEntries((batch) => {
        if (batch.length === 0) {
          resolve(entries)
          return
        }
        entries.push(...batch)
        readBatch()
      }, reject)
    }

    readBatch()
  })
}

async function collectEntryFiles(
  entry: FileSystemEntry,
  prefix: string,
  results: CollectedUploadFile[],
): Promise<void> {
  if (entry.isFile) {
    const file = await new Promise<File>((resolve, reject) => {
      (entry as FileSystemFileEntry).file(resolve, reject)
    })
    const relativePath = prefix ? `${prefix}/${file.name}` : file.name
    results.push({ file, relativePath: normalizeRelativePath(relativePath) })
    return
  }

  if (!entry.isDirectory) {
    return
  }

  const dirReader = (entry as FileSystemDirectoryEntry).createReader()
  const childEntries = await readDirectoryEntries(dirReader)
  const nextPrefix = prefix ? `${prefix}/${entry.name}` : entry.name

  for (const child of childEntries) {
    await collectEntryFiles(child, nextPrefix, results)
  }
}

/**
 * Collect files from a drag-and-drop event, including nested folder contents.
 */
export async function collectFilesFromDataTransfer(
  dataTransfer: DataTransfer,
): Promise<CollectedUploadFile[]> {
  const results: CollectedUploadFile[] = []
  const items = Array.from(dataTransfer.items)

  if (items.length > 0) {
    for (const item of items) {
      if (item.kind !== 'file') {
        continue
      }

      const entry = item.webkitGetAsEntry?.() ?? null
      if (entry) {
        await collectEntryFiles(entry, '', results)
        continue
      }

      const file = item.getAsFile()
      if (!file) {
        continue
      }

      const relativePath = normalizeRelativePath(
        (file as File & { webkitRelativePath?: string }).webkitRelativePath || file.name,
      )
      results.push({ file, relativePath })
    }
  }

  if (results.length === 0) {
    for (const file of Array.from(dataTransfer.files)) {
      const relativePath = normalizeRelativePath(
        (file as File & { webkitRelativePath?: string }).webkitRelativePath || file.name,
      )
      results.push({ file, relativePath })
    }
  }

  return results
}

/**
 * Normalize files selected via <input type="file" webkitdirectory>.
 */
export function collectFilesFromFileList(fileList: FileList | File[]): CollectedUploadFile[] {
  return Array.from(fileList).map((file) => ({
    file,
    relativePath: normalizeRelativePath(
      (file as File & { webkitRelativePath?: string }).webkitRelativePath || file.name,
    ),
  }))
}
