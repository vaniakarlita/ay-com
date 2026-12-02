import { clearSession, saveSession, tokens } from './session';

export const BASE: string = import.meta.env.VITE_API_URL ?? 'http://localhost:8080';

export class ApiError extends Error {
  status: number;

  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

type Options = {
  method?: string;
  body?: unknown;
  auth?: boolean;
};

let refreshing: Promise<boolean> | null = null;

async function refreshTokens(): Promise<boolean> {
  const refreshToken = tokens.refresh;
  if (!refreshToken) return false;
  try {
    const res = await fetch(`${BASE}/api/auth/refresh`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ refreshToken }),
    });
    if (!res.ok) return false;
    const data = await res.json();
    saveSession(data.accessToken, data.refreshToken);
    return true;
  } catch {
    return false;
  }
}

function call(path: string, { method = 'GET', body, auth = false }: Options): Promise<Response> {
  const headers: Record<string, string> = { 'Content-Type': 'application/json' };
  if (auth && tokens.access) headers.Authorization = `Bearer ${tokens.access}`;
  return fetch(`${BASE}${path}`, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  });
}

export async function request<T>(path: string, options: Options = {}): Promise<T> {
  let res: Response;
  try {
    res = await call(path, options);
  } catch {
    throw new ApiError(0, 'Cannot reach the server. Please try again.');
  }

  if (res.status === 401 && options.auth) {
    refreshing ??= refreshTokens().finally(() => {
      refreshing = null;
    });
    if (await refreshing) {
      try {
        res = await call(path, options);
      } catch {
        throw new ApiError(0, 'Cannot reach the server. Please try again.');
      }
    } else {
      clearSession();
    }
  }

  const data = await res.json().catch(() => null);
  if (!res.ok) {
    throw new ApiError(res.status, data?.error ?? 'Something went wrong. Please try again.');
  }
  return data as T;
}

export type RegisterPayload = {
  name: string;
  username: string;
  email: string;
  password: string;
  gender: string;
  dateOfBirth: string;
  profilePictureUrl: string;
  bannerUrl: string;
  securityQuestion: string;
  securityAnswer: string;
  newsletter: boolean;
};

type Tokens = { accessToken: string; refreshToken: string };
type Message = { message: string };

export type CurrentUser = {
  userId: string;
  name?: string;
  username?: string;
  profilePictureUrl?: string;
  bannerUrl?: string;
  bio?: string;
  isPrivate?: boolean;
  createdAt?: string;
  isVerified?: boolean;
  isAdmin?: boolean;
};

type GoogleResult = {
  registered: boolean;
  accessToken: string;
  refreshToken: string;
  email: string;
  name: string;
};

export const authApi = {
  register: (body: RegisterPayload) =>
    request<{ userId: string; message: string }>('/api/auth/register', { method: 'POST', body }),
  verify: (email: string, code: string) =>
    request<Message>('/api/auth/verify', { method: 'POST', body: { email, code } }),
  resendCode: (email: string) =>
    request<Message>('/api/auth/resend-code', { method: 'POST', body: { email } }),
  login: (email: string, password: string) =>
    request<Tokens>('/api/auth/login', { method: 'POST', body: { email, password } }),
  me: () => request<CurrentUser>('/api/me', { auth: true }),
  forgotQuestion: (email: string) =>
    request<{ question: string }>('/api/auth/forgot/question', { method: 'POST', body: { email } }),
  forgotVerify: (email: string, answer: string) =>
    request<{ resetToken: string }>('/api/auth/forgot/verify', { method: 'POST', body: { email, answer } }),
  forgotReset: (email: string, resetToken: string, newPassword: string) =>
    request<Message>('/api/auth/forgot/reset', { method: 'POST', body: { email, resetToken, newPassword } }),
  google: (idToken: string) =>
    request<GoogleResult>('/api/auth/google', { method: 'POST', body: { idToken } }),
  async logout() {
    const refreshToken = tokens.refresh;
    try {
      if (refreshToken) {
        await request<Message>('/api/auth/logout', { method: 'POST', body: { refreshToken } });
      }
    } finally {
      clearSession();
    }
  },
};

export type ThreadMediaItem = {
  id?: string;
  url: string;
  mediaType: string;
  position?: number;
};

export type PollOption = {
  id: string;
  text: string;
  voteCount: number;
  percentage: number;
};

export type PollData = {
  id: string;
  options: PollOption[];
  totalVotes: number;
  expiresAt: string;
  isExpired: boolean;
  votedOptionId?: string;
};

export type ThreadItem = {
  id: string;
  userId: string;
  authorName: string;
  authorUsername: string;
  authorAvatarUrl: string;
  authorIsVerified: boolean;
  content: string;
  replyPermission: string;
  viewPermission?: string;
  categories: string[];
  communityId: string;
  communityName: string;
  isAd: boolean;
  scheduledAt: string;
  createdAt: string;
  likeCount: number;
  replyCount: number;
  repostCount: number;
  bookmarkCount: number;
  likedByMe: boolean;
  repostedByMe: boolean;
  bookmarkedByMe: boolean;
  repostedByName?: string;
  parentId?: string;
  isPinned?: boolean;
  pinnedAt?: string;
  media?: ThreadMediaItem[];
  poll?: PollData;
};

export type CategoryItem = {
  id: string;
  name: string;
};

export type FeedResponse = {
  threads: ThreadItem[];
  nextCursor: string;
  hasMore: boolean;
};

export type CreateThreadPayload = {
  content: string;
  replyPermission?: string;
  viewPermission?: string;
  categories?: string[];
  communityId?: string;
  scheduledAt?: string;
  parentId?: string;
  media?: { url: string; mediaType: string }[];
  poll?: { options: string[]; durationMinutes: number };
};

export type RepliesResponse = {
  replies: ThreadItem[];
  nextCursor: string;
  hasMore: boolean;
};

export type InteractionResponse = {
  success: boolean;
  likeCount: number;
  repostCount: number;
  bookmarkCount: number;
  likedByMe: boolean;
  repostedByMe: boolean;
  bookmarkedByMe: boolean;
};

export type UserSuggestion = {
  id: string;
  name: string;
  username: string;
  profilePictureUrl: string;
  followerCount: number;
  isFollowing: boolean;
};

export type UserProfileResponse = {
  userId: string;
  name: string;
  username: string;
  profilePictureUrl: string;
  bannerUrl?: string;
  bio?: string;
  createdAt?: string;
  followerCount: number;
  followingCount: number;
  isFollowing: boolean;
  isVerified?: boolean;
  isBlocking?: boolean;
  isBlockedBy?: boolean;
};

export type FollowUserItem = {
  userId: string;
  name: string;
  username: string;
  profilePictureUrl: string;
  isFollowing: boolean;
};

export type FollowListResponse = {
  users: FollowUserItem[];
  nextCursor: string;
  hasMore: boolean;
};

export const userApi = {
  follow: (id: string) =>
    request<{ success: boolean; message: string }>(`/api/users/${id}/follow`, {
      method: 'POST',
      auth: true,
    }),
  unfollow: (id: string) =>
    request<{ success: boolean; message: string }>(`/api/users/${id}/follow`, {
      method: 'DELETE',
      auth: true,
    }),
  getProfile: (username: string) =>
    request<UserProfileResponse>(`/api/users/${username}`, { auth: true }),
  getFollowers: (id: string, cursor = '', limit = 20) => {
    const params = new URLSearchParams();
    if (cursor) params.set('cursor', cursor);
    if (limit) params.set('limit', limit.toString());
    const q = params.toString() ? `?${params.toString()}` : '';
    return request<FollowListResponse>(`/api/users/${id}/followers${q}`, { auth: true });
  },
  getFollowing: (id: string, cursor = '', limit = 20) => {
    const params = new URLSearchParams();
    if (cursor) params.set('cursor', cursor);
    if (limit) params.set('limit', limit.toString());
    const q = params.toString() ? `?${params.toString()}` : '';
    return request<FollowListResponse>(`/api/users/${id}/following${q}`, { auth: true });
  },
  getSuggestions: () =>
    request<UserSuggestion[]>('/api/users/suggestions', { auth: true }),
  updateProfile: (body: {
    name?: string;
    username?: string;
    email?: string;
    gender?: string;
    dateOfBirth?: string;
    bio?: string;
    profilePictureUrl?: string;
    bannerUrl?: string;
    isPrivate?: boolean;
    oldPassword?: string;
    newPassword?: string;
  }) =>
    request<{
      user: CurrentUser;
      accessToken?: string;
      refreshToken?: string;
    }>('/api/users/me', {
      method: 'PUT',
      body,
      auth: true,
    }),
  block: (id: string) =>
    request<{ success: boolean; message: string }>(`/api/users/${id}/block`, {
      method: 'POST',
      auth: true,
    }),
  unblock: (id: string) =>
    request<{ success: boolean; message: string }>(`/api/users/${id}/block`, {
      method: 'DELETE',
      auth: true,
    }),
  report: (id: string, body: { reason: string; details?: string }) =>
    request<{ success: boolean; message: string }>(`/api/users/${id}/report`, {
      method: 'POST',
      body,
      auth: true,
    }),
  getBlockedUsers: (cursor = '', limit = 20) => {
    const params = new URLSearchParams();
    if (cursor) params.set('cursor', cursor);
    if (limit) params.set('limit', limit.toString());
    const q = params.toString() ? `?${params.toString()}` : '';
    return request<FollowListResponse>(`/api/users/me/blocked${q}`, { auth: true });
  },
  deactivate: (password: string) =>
    request<{ success: boolean; message: string }>('/api/users/me/deactivate', {
      method: 'POST',
      body: { password },
      auth: true,
    }),
  getNotificationSettings: () =>
    request<{
      notifLike: boolean;
      notifRepost: boolean;
      notifFollow: boolean;
      notifMention: boolean;
      notifCommunity: boolean;
    }>('/api/users/me/notifications', { auth: true }),
  updateNotificationSettings: (body: {
    notifLike: boolean;
    notifRepost: boolean;
    notifFollow: boolean;
    notifMention: boolean;
    notifCommunity: boolean;
  }) =>
    request<{
      notifLike: boolean;
      notifRepost: boolean;
      notifFollow: boolean;
      notifMention: boolean;
      notifCommunity: boolean;
    }>('/api/users/me/notifications', {
      method: 'PUT',
      body,
      auth: true,
    }),
};

export const threadApi = {
  create: (body: CreateThreadPayload) =>
    request<ThreadItem>('/api/threads', { method: 'POST', body, auth: true }),
  feed: (cursor = '', limit = 20, type = 'for-you') => {
    const params = new URLSearchParams();
    if (cursor) params.set('cursor', cursor);
    if (limit) params.set('limit', limit.toString());
    if (type) params.set('type', type);
    const q = params.toString() ? `?${params.toString()}` : '';
    return request<FeedResponse>(`/api/threads/feed${q}`, { auth: true });
  },
  delete: (id: string) =>
    request<{ success: boolean; message: string }>(`/api/threads/${id}`, {
      method: 'DELETE',
      auth: true,
    }),
  categories: () => request<CategoryItem[]>('/api/categories'),
  like: (id: string) =>
    request<InteractionResponse>(`/api/threads/${id}/like`, { method: 'POST', auth: true }),
  unlike: (id: string) =>
    request<InteractionResponse>(`/api/threads/${id}/like`, { method: 'DELETE', auth: true }),
  repost: (id: string) =>
    request<InteractionResponse>(`/api/threads/${id}/repost`, { method: 'POST', auth: true }),
  unrepost: (id: string) =>
    request<InteractionResponse>(`/api/threads/${id}/repost`, { method: 'DELETE', auth: true }),
  bookmark: (id: string) =>
    request<InteractionResponse>(`/api/threads/${id}/bookmark`, { method: 'POST', auth: true }),
  unbookmark: (id: string) =>
    request<InteractionResponse>(`/api/threads/${id}/bookmark`, { method: 'DELETE', auth: true }),
  bookmarks: (query = '', cursor = '', limit = 20) => {
    const params = new URLSearchParams();
    if (query) params.set('q', query);
    if (cursor) params.set('cursor', cursor);
    if (limit) params.set('limit', limit.toString());
    const q = params.toString() ? `?${params.toString()}` : '';
    return request<FeedResponse>(`/api/bookmarks${q}`, { auth: true });
  },
  getById: (id: string) =>
    request<ThreadItem>(`/api/threads/${id}`, { auth: true }),
  votePoll: (threadId: string, optionId: string) =>
    request<{ poll: PollData }>(`/api/threads/${threadId}/poll/vote`, {
      method: 'POST',
      body: { optionId },
      auth: true,
    }),
  replies: (id: string, cursor = '', limit = 20) => {
    const params = new URLSearchParams();
    if (cursor) params.set('cursor', cursor);
    if (limit) params.set('limit', limit.toString());
    const q = params.toString() ? `?${params.toString()}` : '';
    return request<RepliesResponse>(`/api/threads/${id}/replies${q}`, { auth: true });
  },
  userThreads: (userId: string, cursor = '', limit = 20) => {
    const params = new URLSearchParams();
    if (cursor) params.set('cursor', cursor);
    if (limit) params.set('limit', limit.toString());
    const q = params.toString() ? `?${params.toString()}` : '';
    return request<FeedResponse>(`/api/users/${userId}/threads${q}`, { auth: true });
  },
  userReplies: (userId: string, cursor = '', limit = 20) => {
    const params = new URLSearchParams();
    if (cursor) params.set('cursor', cursor);
    if (limit) params.set('limit', limit.toString());
    const q = params.toString() ? `?${params.toString()}` : '';
    return request<FeedResponse>(`/api/users/${userId}/replies${q}`, { auth: true });
  },
  userLikes: (userId: string, cursor = '', limit = 20) => {
    const params = new URLSearchParams();
    if (cursor) params.set('cursor', cursor);
    if (limit) params.set('limit', limit.toString());
    const q = params.toString() ? `?${params.toString()}` : '';
    return request<FeedResponse>(`/api/users/${userId}/likes${q}`, { auth: true });
  },
  userMedia: (userId: string, cursor = '', limit = 20) => {
    const params = new URLSearchParams();
    if (cursor) params.set('cursor', cursor);
    if (limit) params.set('limit', limit.toString());
    const q = params.toString() ? `?${params.toString()}` : '';
    return request<FeedResponse>(`/api/users/${userId}/media${q}`, { auth: true });
  },
  togglePin: (threadId: string) =>
    request<{ success: boolean; isPinned: boolean; message: string }>(`/api/threads/${threadId}/pin`, {
      method: 'POST',
      auth: true,
    }),
  pin: (threadId: string) =>
    request<{ success: boolean; isPinned: boolean; message: string }>(`/api/threads/${threadId}/pin`, {
      method: 'PUT',
      auth: true,
    }),
  unpin: (threadId: string) =>
    request<{ success: boolean; isPinned: boolean; message: string }>(`/api/threads/${threadId}/pin`, {
      method: 'DELETE',
      auth: true,
    }),
};

export type TrendingHashtag = {
  hashtag: string;
  count: number;
};

export type SuggestedUser = {
  userId: string;
  name: string;
  username: string;
  avatarUrl: string;
  isVerified: boolean;
};

export type SearchPerson = {
  userId: string;
  name: string;
  username: string;
  avatarUrl: string;
  bio: string;
  isVerified: boolean;
  isPrivate: boolean;
  isFollowing: boolean;
};

export type SearchParams = {
  q?: string;
  hashtag?: string;
  tab?: 'top' | 'latest' | 'people' | 'media';
  filter?: 'everyone' | 'following' | 'verified';
  category?: string;
  page?: number;
  limit?: number;
  cursor?: string;
};

export type SearchResult = {
  people?: SearchPerson[];
  threads?: ThreadItem[];
  nextCursor?: string;
  hasMore?: boolean;
  page?: number;
  limit?: number;
};

export const exploreApi = {
  getTrending: (limit = 10) =>
    request<{ trends: TrendingHashtag[] }>(`/api/explore/trending?limit=${limit}`, { auth: true }),
  suggest: (q: string) =>
    request<{ users: SuggestedUser[] }>(`/api/explore/suggest?q=${encodeURIComponent(q)}`, { auth: true }),
  search: (params: SearchParams) => {
    const qp = new URLSearchParams();
    if (params.q) qp.set('q', params.q);
    if (params.hashtag) qp.set('hashtag', params.hashtag);
    if (params.tab) qp.set('tab', params.tab);
    if (params.filter) qp.set('filter', params.filter);
    if (params.category) qp.set('category', params.category);
    if (params.page) qp.set('page', params.page.toString());
    if (params.limit) qp.set('limit', params.limit.toString());
    if (params.cursor) qp.set('cursor', params.cursor);
    return request<SearchResult>(`/api/explore/search?${qp.toString()}`, { auth: true });
  },
};

function resolveUploadUrl(url: string): string {
  return url.startsWith('/') ? `${BASE}${url}` : url;
}

export async function uploadImage(file: File, kind: 'profile' | 'banner'): Promise<string> {
  const form = new FormData();
  form.append('kind', kind);
  form.append('file', file);

  let res: Response;
  try {
    res = await fetch(`${BASE}/api/uploads/image`, { method: 'POST', body: form });
  } catch {
    throw new ApiError(0, 'Cannot reach the server. Please try again.');
  }

  const data = await res.json().catch(() => null);
  if (!res.ok) {
    throw new ApiError(res.status, data?.error ?? 'Image upload failed. Please try again.');
  }
  return resolveUploadUrl(data.url as string);
}

export type AdminCategory = {
  id: string;
  name: string;
};

export type AdminUser = {
  id: string;
  name: string;
  username: string;
  email: string;
  avatar_url?: string;
  avatarUrl?: string;
  is_active?: boolean;
  isActive?: boolean;
  is_banned?: boolean;
  isBanned?: boolean;
  is_deactivated?: boolean;
  isDeactivated?: boolean;
  is_admin?: boolean;
  isAdmin?: boolean;
  is_verified?: boolean;
  isVerified?: boolean;
  created_at?: string;
  createdAt?: string;
};

export type AdminReport = {
  id: string;
  reporter_id?: string;
  reporterId: string;
  reported_id?: string;
  reportedId: string;
  reason: string;
  details: string;
  status: string;
  created_at?: string;
  createdAt: string;
  reporter?: {
    id: string;
    name: string;
    username: string;
    avatar_url?: string;
    avatarUrl?: string;
    is_banned?: boolean;
    isBanned?: boolean;
  };
  reported?: {
    id: string;
    name: string;
    username: string;
    avatar_url?: string;
    avatarUrl?: string;
    is_banned?: boolean;
    isBanned?: boolean;
  };
};

export const adminApi = {
  listUsers: (params?: { q?: string; page?: number; limit?: number }) => {
    const qp = new URLSearchParams();
    if (params?.q) qp.set('q', params.q);
    if (params?.page) qp.set('page', params.page.toString());
    if (params?.limit) qp.set('limit', params.limit.toString());
    const query = qp.toString() ? `?${qp.toString()}` : '';
    return request<{ users: AdminUser[]; total: number; page: number; limit: number }>(`/api/admin/users${query}`, { auth: true });
  },
  getUsers: (params?: { q?: string; page?: number; limit?: number }) => {
    const qp = new URLSearchParams();
    if (params?.q) qp.set('q', params.q);
    if (params?.page) qp.set('page', params.page.toString());
    if (params?.limit) qp.set('limit', params.limit.toString());
    const query = qp.toString() ? `?${qp.toString()}` : '';
    return request<{ users: AdminUser[]; total: number; page: number; limit: number }>(`/api/admin/users${query}`, { auth: true });
  },
  banUser: (id: string, reason: string) =>
    request<{ success: boolean; message: string }>(`/api/admin/users/${id}/ban`, {
      method: 'POST',
      body: { reason },
      auth: true,
    }),
  unbanUser: (id: string) =>
    request<{ success: boolean; message: string }>(`/api/admin/users/${id}/unban`, {
      method: 'POST',
      auth: true,
    }),
  listReports: (params?: { status?: string; page?: number; limit?: number }) => {
    const qp = new URLSearchParams();
    if (params?.status) qp.set('status', params.status);
    if (params?.page) qp.set('page', params.page.toString());
    if (params?.limit) qp.set('limit', params.limit.toString());
    const query = qp.toString() ? `?${qp.toString()}` : '';
    return request<{ reports: AdminReport[]; total: number; page: number; limit: number }>(`/api/admin/reports${query}`, { auth: true });
  },
  getReports: (params?: { status?: string; page?: number; limit?: number }) => {
    const qp = new URLSearchParams();
    if (params?.status) qp.set('status', params.status);
    if (params?.page) qp.set('page', params.page.toString());
    if (params?.limit) qp.set('limit', params.limit.toString());
    const query = qp.toString() ? `?${qp.toString()}` : '';
    return request<{ reports: AdminReport[]; total: number; page: number; limit: number }>(`/api/admin/reports${query}`, { auth: true });
  },
  resolveReport: (id: string, action: 'accept' | 'dismiss' | 'reject') =>
    request<{ success: boolean; message: string }>(`/api/admin/reports/${id}/resolve`, {
      method: 'POST',
      body: { action: action === 'reject' ? 'dismiss' : action },
      auth: true,
    }),
  listCategories: () =>
    request<AdminCategory[]>(`/api/admin/categories`, { auth: true }),
  getCategories: async () => {
    const categories = await request<AdminCategory[]>(`/api/admin/categories`, { auth: true });
    return { categories };
  },
  createCategory: (name: string) =>
    request<{ success: boolean; message: string; category: AdminCategory }>(`/api/admin/categories`, {
      method: 'POST',
      body: { name },
      auth: true,
    }),
  updateCategory: (id: string, name: string) =>
    request<{ success: boolean; message: string; category: AdminCategory }>(`/api/admin/categories/${id}`, {
      method: 'PUT',
      body: { name },
      auth: true,
    }),
  deleteCategory: (id: string) =>
    request<{ success: boolean; message: string }>(`/api/admin/categories/${id}`, {
      method: 'DELETE',
      auth: true,
    }),
  listPendingCommunities: (page = 1, limit = 25) =>
    request<{ communities: CommunityItem[]; total: number; page: number; limit: number; hasMore: boolean }>(
      `/api/admin/communities/pending?page=${page}&limit=${limit}`,
      { auth: true }
    ),
  reviewCommunity: (id: string, action: 'approve' | 'reject') =>
    request<{ success: boolean; message: string }>(`/api/admin/communities/${id}/review`, {
      method: 'POST',
      body: { action },
      auth: true,
    }),
  listCommunityCategories: () =>
    request<CommunityCategory[]>(`/api/admin/community-categories`, { auth: true }),
  createCommunityCategory: (name: string) =>
    request<CommunityCategory>(`/api/admin/community-categories`, {
      method: 'POST',
      body: { name },
      auth: true,
    }),
  updateCommunityCategory: (id: string, name: string) =>
    request<CommunityCategory>(`/api/admin/community-categories/${id}`, {
      method: 'PUT',
      body: { name },
      auth: true,
    }),
  deleteCommunityCategory: (id: string) =>
    request<{ success: boolean; message: string }>(`/api/admin/community-categories/${id}`, {
      method: 'DELETE',
      auth: true,
    }),
  listPremiumRequests: (status = 'pending', page = 1, limit = 25) =>
    request<{ requests: PremiumVerificationRequest[]; total: number; page: number; limit: number }>(
      `/api/admin/premium/requests?status=${encodeURIComponent(status)}&page=${page}&limit=${limit}`,
      { auth: true }
    ),
  reviewPremiumRequest: (id: string, action: 'approve' | 'reject') =>
    request<{ success: boolean; message: string }>(`/api/admin/premium/requests/${id}/review`, {
      method: 'POST',
      body: { action },
      auth: true,
    }),
  sendNewsletter: (subject: string, body: string) =>
    request<{ success: boolean; recipients: number }>('/api/admin/newsletter', {
      method: 'POST',
      body: { subject, body },
      auth: true,
    }),
};

export type NotificationItem = {
  id: string;
  type: 'like' | 'repost' | 'follow' | 'mention' | string;
  threadId?: string;
  isRead: boolean;
  createdAt: string;
  actor: {
    userId: string;
    name: string;
    username: string;
    profilePictureUrl?: string;
    isVerified?: boolean;
  };
};

export const notificationApi = {
  list: (params?: { filter?: 'all' | 'mentions'; limit?: number; cursor?: string }) => {
    const qp = new URLSearchParams();
    if (params?.filter) qp.set('filter', params.filter);
    if (params?.limit) qp.set('limit', params.limit.toString());
    if (params?.cursor) qp.set('cursor', params.cursor);
    const query = qp.toString() ? `?${qp.toString()}` : '';
    return request<{ notifications: NotificationItem[]; nextCursor?: string; hasMore: boolean }>(`/api/notifications${query}`, { auth: true });
  },
  markAsRead: (notificationId?: string) =>
    request<{ success: boolean; unreadCount: number }>('/api/notifications/read', {
      method: 'POST',
      body: { notificationId: notificationId || '' },
      auth: true,
    }),
  getUnreadCount: () =>
    request<{ unreadCount: number }>('/api/notifications/unread-count', { auth: true }),
  getStreamTicket: () =>
    request<{ ticket: string }>('/api/notifications/stream-ticket', {
      method: 'POST',
      auth: true,
    }),
};

export type CommunityCategory = {
  id: string;
  name: string;
};

export type CommunityItem = {
  id: string;
  name: string;
  description: string;
  icon_url: string;
  banner_url: string;
  rules: string[];
  categories: string[];
  creator_id: string;
  status: string;
  member_count: number;
  created_at: string;
  my_role?: string;
  my_status?: string;
};

export type CommunityMember = {
  userId: string;
  username: string;
  name: string;
  profilePictureUrl?: string;
  role: 'owner' | 'moderator' | 'member';
  status: 'approved' | 'pending';
  joinedAt: string;
};

export const communityApi = {
  create: (data: {
    name: string;
    description: string;
    iconUrl: string;
    bannerUrl: string;
    categoryIds: string[];
    rules: string[];
  }) =>
    request<CommunityItem>('/api/communities', {
      method: 'POST',
      body: data,
      auth: true,
    }),
  list: (params: {
    filter?: 'joined' | 'pending' | 'available' | string;
    q?: string;
    category?: string;
    page?: number;
    limit?: number;
  }) => {
    const qp = new URLSearchParams();
    if (params.filter) qp.set('filter', params.filter);
    if (params.q) qp.set('q', params.q);
    if (params.category) qp.set('category', params.category);
    if (params.page) qp.set('page', params.page.toString());
    if (params.limit) qp.set('limit', params.limit.toString());
    const query = qp.toString() ? `?${qp.toString()}` : '';
    return request<{ communities: CommunityItem[]; total: number; page: number; limit: number; hasMore: boolean }>(
      `/api/communities${query}`,
      { auth: true }
    );
  },
  get: (id: string) =>
    request<{ community: CommunityItem }>(`/api/communities/${id}`, { auth: true }),
  join: (id: string) =>
    request<{ success: boolean; message: string }>(`/api/communities/${id}/join`, {
      method: 'POST',
      auth: true,
    }),
  listMembers: (id: string, params?: { roleFilter?: string; page?: number; limit?: number }) => {
    const qp = new URLSearchParams();
    if (params?.roleFilter) qp.set('roleFilter', params.roleFilter);
    if (params?.page) qp.set('page', params.page.toString());
    if (params?.limit) qp.set('limit', params.limit.toString());
    const query = qp.toString() ? `?${qp.toString()}` : '';
    return request<{ members: CommunityMember[]; total: number; page: number; limit: number; hasMore: boolean }>(
      `/api/communities/${id}/members${query}`,
      { auth: true }
    );
  },
  reviewJoin: (id: string, userId: string, action: 'approve' | 'reject') =>
    request<{ success: boolean; message: string }>(`/api/communities/${id}/members/${userId}/review`, {
      method: 'POST',
      body: { action },
      auth: true,
    }),
  updateRole: (id: string, userId: string, role: 'moderator' | 'member') =>
    request<{ success: boolean; message: string }>(`/api/communities/${id}/members/${userId}/role`, {
      method: 'POST',
      body: { role },
      auth: true,
    }),
  listCategories: () =>
    request<CommunityCategory[]>('/api/community-categories'),
  listThreads: (id: string, params?: { sort?: string; limit?: number; cursor?: string }) => {
    const qp = new URLSearchParams();
    if (params?.sort) qp.set('sort', params.sort);
    if (params?.limit) qp.set('limit', params.limit.toString());
    if (params?.cursor) qp.set('cursor', params.cursor);
    const query = qp.toString() ? `?${qp.toString()}` : '';
    return request<{ threads: any[]; nextCursor?: string; hasMore: boolean }>(
      `/api/communities/${id}/threads${query}`,
      { auth: true }
    );
  },
};

export type MessageParticipant = {
  userId: string;
  name: string;
  username: string;
  profilePictureUrl: string;
  isVerified: boolean;
  joinedAt: string;
};

export type SharedThreadPreview = {
  available: boolean;
  reason?: string;
  id?: string;
  authorName?: string;
  authorUsername?: string;
  content?: string;
  createdAt?: string;
};

export type ChatMessage = {
  id: string;
  conversationId: string;
  senderId: string;
  content: string;
  mediaUrl: string;
  mediaType: string;
  sharedThreadId: string;
  sharedThread?: SharedThreadPreview;
  isUnsent: boolean;
  clientId?: string;
  createdAt: string;
  pending?: boolean;
};

export type Conversation = {
  id: string;
  isGroup: boolean;
  name: string;
  createdBy: string;
  participants: MessageParticipant[];
  lastMessage?: ChatMessage;
  createdAt: string;
  updatedAt: string;
};

export async function uploadChatMedia(file: File): Promise<{ url: string; mediaType: string }> {
  const form = new FormData();
  form.append('file', file);

  let res: Response;
  try {
    res = await fetch(`${BASE}/api/uploads/media`, { method: 'POST', body: form });
  } catch {
    throw new ApiError(0, 'Cannot reach the server. Please try again.');
  }

  const data = await res.json().catch(() => null);
  if (!res.ok) {
    throw new ApiError(res.status, data?.error ?? 'Media upload failed. Please try again.');
  }
  return { url: resolveUploadUrl(data.url as string), mediaType: data.mediaType as string };
}

export const messageApi = {
  getWSTicket: () =>
    request<{ ticket: string }>('/api/messages/ws-ticket', { method: 'POST', auth: true }),
  listConversations: (q = '') => {
    const query = q.trim() ? `?q=${encodeURIComponent(q.trim())}` : '';
    return request<{ conversations: Conversation[]; total: number }>(`/api/messages/conversations${query}`, { auth: true });
  },
  createDirect: (targetUserId: string) =>
    request<{ conversation: Conversation }>('/api/messages/conversations/direct', {
      method: 'POST',
      body: { targetUserId },
      auth: true,
    }),
  createGroup: (name: string, participantIds: string[]) =>
    request<{ conversation: Conversation }>('/api/messages/conversations/group', {
      method: 'POST',
      body: { name, participantIds },
      auth: true,
    }),
  getConversation: (id: string) =>
    request<{ conversation: Conversation }>(`/api/messages/conversations/${id}`, { auth: true }),
  deleteConversation: (id: string) =>
    request<{ success: boolean; message: string }>(`/api/messages/conversations/${id}`, {
      method: 'DELETE',
      auth: true,
    }),
  addParticipant: (conversationId: string, userId: string) =>
    request<{ success: boolean; message: string }>(`/api/messages/conversations/${conversationId}/participants`, {
      method: 'POST',
      body: { userId },
      auth: true,
    }),
  removeParticipant: (conversationId: string, userId: string) =>
    request<{ success: boolean; message: string }>(`/api/messages/conversations/${conversationId}/participants/${userId}`, {
      method: 'DELETE',
      auth: true,
    }),
  listMessages: (conversationId: string, params?: { cursor?: string; after?: string; limit?: number }) => {
    const qp = new URLSearchParams();
    if (params?.cursor) qp.set('cursor', params.cursor);
    if (params?.after) qp.set('after', params.after);
    if (params?.limit) qp.set('limit', params.limit.toString());
    const query = qp.toString() ? `?${qp.toString()}` : '';
    return request<{ messages: ChatMessage[]; nextCursor: string; hasMore: boolean }>(
      `/api/messages/conversations/${conversationId}/messages${query}`,
      { auth: true }
    );
  },
  sendMessage: (
    conversationId: string,
    body: { content?: string; mediaUrl?: string; mediaType?: string; sharedThreadId?: string; clientId?: string }
  ) =>
    request<{ message: ChatMessage }>(`/api/messages/conversations/${conversationId}/messages`, {
      method: 'POST',
      body,
      auth: true,
    }),
  unsendMessage: (messageId: string) =>
    request<{ success: boolean; message: string }>(`/api/messages/${messageId}`, {
      method: 'DELETE',
      auth: true,
    }),
  searchMessages: (q: string, conversationId = '') => {
    const qp = new URLSearchParams({ q });
    if (conversationId) qp.set('conversationId', conversationId);
    return request<{ messages: ChatMessage[]; total: number }>(`/api/messages/search?${qp.toString()}`, { auth: true });
  },
};

export type PremiumVerificationRequest = {
  id: string;
  userId: string;
  name?: string;
  username?: string;
  profilePictureUrl?: string;
  reason: string;
  facePhotoUrl: string;
  status: string;
  createdAt: string;
};

export type PremiumStatus = {
  verificationStatus: 'none' | 'pending' | 'approved' | 'rejected' | string;
  isPremium: boolean;
  plan: string;
  expiresAt: string;
};

export type PaymentHistoryItem = {
  id: string;
  plan: string;
  amount_cents: number;
  currency: string;
  status: string;
  created_at: string;
};

export const premiumApi = {
  getStatus: () =>
    request<PremiumStatus>('/api/premium/status', { auth: true }),
  submitVerification: (body: { nationalId: string; reason: string; facePhotoUrl: string }) =>
    request<{ success: boolean; message: string }>('/api/premium/verify', {
      method: 'POST',
      body,
      auth: true,
    }),
  checkout: (plan: 'monthly' | 'yearly') =>
    request<{ checkoutUrl: string; sessionId: string }>('/api/premium/checkout', {
      method: 'POST',
      body: {
        plan,
        successUrl: `${window.location.origin}/premium?checkout=success`,
        cancelUrl: `${window.location.origin}/premium?checkout=canceled`,
      },
      auth: true,
    }),
  getPayments: () =>
    request<{ payments: PaymentHistoryItem[]; total: number }>('/api/premium/payments', { auth: true }),
};

export type AISource = {
  threadId: string;
  communityId?: string;
  snippet: string;
  url: string;
};

export type AIChatMessage = {
  id: string;
  role: 'user' | 'assistant' | string;
  content: string;
  sources?: AISource[];
  createdAt?: string;
};

export type CommunityNoteItem = {
  id: string;
  threadId: string;
  userId: string;
  content: string;
  helpfulCount: number;
  notHelpfulCount: number;
  myRating: boolean | null;
  createdAt: string;
};

export const aiApi = {
  chat: (question: string) =>
    request<{ answer: string; sources: AISource[] }>('/api/ai/chat', {
      method: 'POST',
      body: { question },
      auth: true,
    }),
  getHistory: () =>
    request<{ messages: AIChatMessage[] }>('/api/ai/chat/history', { auth: true }),
  clearHistory: () =>
    request<{ success: boolean }>('/api/ai/chat/history', {
      method: 'DELETE',
      auth: true,
    }),
};

export const notesApi = {
  get: (threadId: string) =>
    request<{ summary: string; aiGenerated: boolean; notes: CommunityNoteItem[] }>(`/api/threads/${threadId}/notes`, {
      auth: true,
    }),
  add: (threadId: string, content: string) =>
    request<{ note: CommunityNoteItem }>(`/api/threads/${threadId}/notes`, {
      method: 'POST',
      body: { content },
      auth: true,
    }),
  rate: (noteId: string, isHelpful: boolean) =>
    request<{ success: boolean }>(`/api/notes/${noteId}/rate`, {
      method: 'POST',
      body: { isHelpful },
      auth: true,
    }),
};