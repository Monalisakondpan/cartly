// Base URL of the Cartly backend. Override with VITE_API_URL, e.g. when port 8080 is taken.
export const API_URL: string = import.meta.env.VITE_API_URL ?? 'http://localhost:8080'
