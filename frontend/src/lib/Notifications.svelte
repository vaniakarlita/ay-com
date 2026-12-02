<script lang="ts">
  import { onMount } from 'svelte';
  import { notificationApi, type NotificationItem } from './api';
  import { unreadCount, latestNotification } from './stores/notification';
  import { navigate } from './router';

  let activeTab = $state<'all' | 'mentions'>('all');
  let notifications = $state<NotificationItem[]>([]);
  let loading = $state(false);
  let nextCursor = $state('');
  let hasMore = $state(false);
  let errorMsg = $state('');

  onMount(() => {
    loadNotifications(true);
    markAllAsRead();
  });

  $effect(() => {
    if ($latestNotification) {
      if (activeTab === 'all' || (activeTab === 'mentions' && $latestNotification.type === 'mention')) {
        notifications = [$latestNotification, ...notifications.filter((n) => n.id !== $latestNotification?.id)];
      }
    }
  });

  function switchTab(tab: 'all' | 'mentions') {
    activeTab = tab;
    notifications = [];
    nextCursor = '';
    hasMore = false;
    loadNotifications(true);
  }

  async function loadNotifications(reset = false) {
    loading = true;
    errorMsg = '';
    try {
      const res = await notificationApi.list({
        filter: activeTab,
        limit: 20,
        cursor: reset ? '' : nextCursor,
      });
      notifications = reset ? res.notifications : [...notifications, ...res.notifications];
      nextCursor = res.nextCursor || '';
      hasMore = res.hasMore;
    } catch (err: any) {
      errorMsg = err.message || 'Failed to load notifications';
    } finally {
      loading = false;
    }
  }

  async function markAllAsRead() {
    try {
      const res = await notificationApi.markAsRead();
      unreadCount.set(res.unreadCount);
    } catch {
      // ignore
    }
  }

  function openActorProfile(e: MouseEvent, notif: NotificationItem) {
    e.preventDefault();
    e.stopPropagation();
    if (notif.actor?.username) {
      navigate(`/profile/${notif.actor.username}`);
    }
  }

  function handleItemClick(e: MouseEvent, notif: NotificationItem) {
    e.preventDefault();
    if (activeTab === 'mentions' || notif.type === 'follow' || notif.type === 'mention' || !notif.threadId) {
      if (notif.actor?.username) {
        navigate(`/profile/${notif.actor.username}`);
      }
    } else {
      navigate(`/thread/${notif.threadId}`);
    }
  }

  function formatTime(iso: string): string {
    const d = new Date(iso);
    const now = new Date();
    const sec = Math.floor((now.getTime() - d.getTime()) / 1000);
    if (sec < 60) return `${Math.max(1, sec)}s`;
    const min = Math.floor(sec / 60);
    if (min < 60) return `${min}m`;
    const hr = Math.floor(min / 60);
    if (hr < 24) return `${hr}h`;
    return d.toLocaleDateString();
  }
</script>

<div class="notifications-page">
  <header class="header">
    <h2>Notifications</h2>
    <div class="tabs" role="tablist">
      <button
        class="tab-btn"
        class:active={activeTab === 'all'}
        role="tab"
        aria-selected={activeTab === 'all'}
        onclick={() => switchTab('all')}
      >
        All
      </button>
      <button
        class="tab-btn"
        class:active={activeTab === 'mentions'}
        role="tab"
        aria-selected={activeTab === 'mentions'}
        onclick={() => switchTab('mentions')}
      >
        Mentions
      </button>
    </div>
  </header>

  {#if errorMsg}
    <div class="alert alert-error" role="alert">{errorMsg}</div>
  {/if}

  <div class="list">
    {#each notifications as notif (notif.id)}
      <a
        href={notif.type === 'follow' || !notif.threadId || activeTab === 'mentions' ? `/profile/${notif.actor.username}` : `/thread/${notif.threadId}`}
        class="notif-item"
        class:unread={!notif.isRead}
        onclick={(e) => handleItemClick(e, notif)}
      >
        <div class="icon-wrap type-{notif.type}">
          {#if notif.type === 'like'}
            <svg viewBox="0 0 24 24" class="icon icon-like"><path d="M12 21.35l-1.45-1.32C5.4 15.36 2 12.28 2 8.5 2 5.42 4.42 3 7.5 3c1.74 0 3.41.81 4.5 2.09C13.09 3.81 14.76 3 16.5 3 19.58 3 22 5.42 22 8.5c0 3.78-3.4 6.86-8.55 11.54L12 21.35z"/></svg>
          {:else if notif.type === 'repost'}
            <svg viewBox="0 0 24 24" class="icon icon-repost"><path d="M7 7h10v3l4-4-4-4v3H5v6h2V7zm10 10H7v-3l-4 4 4 4v-3h12v-6h-2v4z"/></svg>
          {:else if notif.type === 'follow'}
            <svg viewBox="0 0 24 24" class="icon icon-follow"><path d="M16 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2 M8 7a4 4 0 1 0 8 0a4 4 0 1 0-8 0 M20 8v6 M23 11h-6"/></svg>
          {:else if notif.type === 'mention'}
            <svg viewBox="0 0 24 24" class="icon icon-mention"><path d="M12 2a10 10 0 0 0-10 10c0 5.52 4.48 10 10 10 3.03 0 5.75-1.34 7.6-3.46l-1.5-1.3A7.95 7.95 0 0 1 12 20a8 8 0 1 1 8-8v1.5a1.5 1.5 0 0 1-3 0V8h-2v1.1A4.97 4.97 0 0 0 12 7a5 5 0 1 0 5 5v1.5a3.5 3.5 0 0 0 7 0V12A10 10 0 0 0 12 2zm0 8a3 3 0 1 1 0 6 3 3 0 0 1 0-6z"/></svg>
          {:else}
            <svg viewBox="0 0 24 24" class="icon"><path d="M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9"/></svg>
          {/if}
        </div>

        <div class="content-wrap">
          <div class="actor-row">
            <button
              type="button"
              class="actor-link"
              onclick={(e) => openActorProfile(e, notif)}
            >
              <div class="avatar-ph">
                {#if notif.actor.profilePictureUrl}
                  <img src={notif.actor.profilePictureUrl} alt="" />
                {:else}
                  <span>{notif.actor.name ? notif.actor.name.charAt(0).toUpperCase() : '?'}</span>
                {/if}
              </div>
              <span class="actor-name">
                <strong>{notif.actor.name}</strong>
                {#if notif.actor.isVerified}
                  <span class="verified-badge">✓</span>
                {/if}
                <span class="text-muted">@{notif.actor.username}</span>
              </span>
            </button>
            <span class="dot">·</span>
            <span class="time text-muted">{formatTime(notif.createdAt)}</span>
          </div>

          <div class="desc-row">
            {#if notif.type === 'like'}
              <span>liked your thread</span>
            {:else if notif.type === 'repost'}
              <span>reposted your thread</span>
            {:else if notif.type === 'follow'}
              <span>followed you</span>
            {:else if notif.type === 'mention'}
              <span>mentioned you in a thread</span>
            {:else}
              <span>interacted with you</span>
            {/if}
          </div>
        </div>
      </a>
    {/each}

    {#if loading}
      <div class="skeleton-list">
        <div class="skeleton-item"></div>
        <div class="skeleton-item"></div>
        <div class="skeleton-item"></div>
      </div>
    {:else if notifications.length === 0}
      <div class="empty-state">
        <p>No notifications yet</p>
        <span class="empty-sub">When people interact with you or your threads, you'll see it here.</span>
      </div>
    {/if}

    {#if hasMore && !loading}
      <div class="load-more">
        <button class="btn btn-outline" onclick={() => loadNotifications(false)}>Load more</button>
      </div>
    {/if}
  </div>
</div>

<style>
  .notifications-page {
    max-width: 600px;
    margin: 0 auto;
    border-right: 1px solid var(--border-color, #e2e8f0);
    border-left: 1px solid var(--border-color, #e2e8f0);
    min-height: 100vh;
  }

  .header {
    position: sticky;
    top: 0;
    background: var(--bg-card, rgba(255, 255, 255, 0.85));
    backdrop-filter: blur(8px);
    z-index: 10;
    border-bottom: 1px solid var(--border-color, #e2e8f0);
  }

  .header h2 {
    margin: 0;
    padding: 1rem 1rem 0.5rem;
    font-size: 1.25rem;
    font-weight: 700;
  }

  .tabs {
    display: flex;
    border-top: 1px solid var(--border-color, #e2e8f0);
  }

  .tab-btn {
    flex: 1;
    background: none;
    border: none;
    padding: 0.85rem;
    font-size: 0.95rem;
    font-weight: 600;
    color: var(--text-muted, #64748b);
    cursor: pointer;
    text-align: center;
    position: relative;
    transition: background 0.15s ease;
  }

  .tab-btn:hover {
    background: var(--bg-hover, #f8fafc);
  }

  .tab-btn.active {
    color: var(--primary, #0284c7);
  }

  .tab-btn.active::after {
    content: '';
    position: absolute;
    bottom: 0;
    left: 25%;
    right: 25%;
    height: 3px;
    background: var(--primary, #0284c7);
    border-radius: 9999px;
  }

  .alert-error {
    padding: 0.75rem 1rem;
    background: #fef2f2;
    color: #991b1b;
    margin: 1rem;
    border-radius: 0.375rem;
    font-size: 0.9rem;
  }

  .list {
    display: flex;
    flex-direction: column;
  }

  .notif-item {
    display: flex;
    gap: 1rem;
    padding: 1rem;
    border-bottom: 1px solid var(--border-color, #e2e8f0);
    text-decoration: none;
    color: inherit;
    transition: background 0.15s ease;
  }

  .notif-item:hover {
    background: var(--bg-hover, #f8fafc);
  }

  .notif-item.unread {
    background: rgba(2, 132, 199, 0.04);
  }

  .icon-wrap {
    width: 32px;
    height: 32px;
    display: flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }

  .icon {
    width: 24px;
    height: 24px;
    fill: currentColor;
  }

  .icon-like { fill: #ef4444; }
  .icon-repost { fill: #10b981; }
  .icon-follow { fill: #0284c7; }
  .icon-mention { fill: #8b5cf6; }

  .content-wrap {
    flex: 1;
  }

  .actor-row {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    margin-bottom: 0.35rem;
    font-size: 0.9rem;
  }

  .actor-link {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
    background: none;
    border: none;
    padding: 0;
    margin: 0;
    color: inherit;
    font: inherit;
    cursor: pointer;
    text-align: left;

    &:hover .actor-name strong {
      text-decoration: underline;
    }
  }

  .avatar-ph {
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: #cbd5e1;
    display: flex;
    align-items: center;
    justify-content: center;
    overflow: hidden;
    font-size: 0.8rem;
    font-weight: 700;
  }

  .avatar-ph img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }

  .verified-badge {
    color: #0284c7;
    font-weight: bold;
    font-size: 0.85rem;
  }

  .dot {
    color: var(--text-muted, #94a3b8);
  }

  .text-muted {
    color: var(--text-muted, #64748b);
    font-size: 0.85rem;
  }

  .desc-row {
    font-size: 0.95rem;
    color: var(--text-color, #1e293b);
  }

  .empty-state {
    text-align: center;
    padding: 4rem 1.5rem;
    color: var(--text-muted, #64748b);
  }

  .empty-state p {
    font-size: 1.15rem;
    font-weight: 700;
    margin: 0 0 0.5rem;
    color: var(--text-color, #0f172a);
  }

  .empty-sub {
    font-size: 0.9rem;
  }

  .skeleton-list {
    padding: 1rem;
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  .skeleton-item {
    height: 60px;
    background: linear-gradient(90deg, #f1f5f9 25%, #e2e8f0 50%, #f1f5f9 75%);
    background-size: 200% 100%;
    animation: skeleton-shimmer 1.5s infinite;
    border-radius: 0.375rem;
  }

  @keyframes skeleton-shimmer {
    0% { background-position: 200% 0; }
    100% { background-position: -200% 0; }
  }

  .load-more {
    padding: 1rem;
    display: flex;
    justify-content: center;
  }

  .btn {
    padding: 0.5rem 1.25rem;
    border-radius: 9999px;
    font-weight: 600;
    font-size: 0.9rem;
    cursor: pointer;
    border: none;
  }

  .btn-outline {
    background: transparent;
    border: 1px solid var(--border-color, #cbd5e1);
    color: inherit;
  }
</style>
