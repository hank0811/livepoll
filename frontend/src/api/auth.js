import { request } from './client';

export const signup = (body) => request('/auth/signup', { method: 'POST', body });
export const login = (body) => request('/auth/login', { method: 'POST', body });
