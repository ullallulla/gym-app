export class ApiError extends Error {
  status: number;
  constructor(status: number, message?: string) {
    super(message || `Response status: ${status}`);
    this.status = status;
  }
}

export async function toApiError(response: Response): Promise<ApiError> {
  const message = (await response.text()).trim();
  return new ApiError(response.status, message);
}
