import { AdminContentError } from '~/utils/admin-request'

const maxImageBytes = 5 * 1024 * 1024
export const imageFileTypes = 'image/png,image/jpeg'

export function imageFileProblem(file: File) {
  if (file.size > maxImageBytes) return 'image_too_large'
  if (!imageFileTypes.split(',').includes(file.type) || file.size === 0) return 'image_file_invalid'
}

export function imageUploadProblem(error: unknown) {
  if (error instanceof AdminContentError) {
    if (error.status === 413) return 'image_too_large'
    if ([400, 415, 422].includes(error.status)) return 'image_file_invalid'
    if (error.code === 'image_limit') return 'image_upload_limit'
    if (error.status === 409) return 'image_upload_conflict'
    if ([401, 403].includes(error.status)) return 'image_upload_access'
  }
  return 'image_upload_failed'
}
