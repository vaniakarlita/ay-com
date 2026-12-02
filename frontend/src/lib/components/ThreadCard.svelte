<script lang="ts">
  import { exploreApi, messageApi, threadApi, type Conversation, type PollData, type SuggestedUser, type ThreadItem } from '../api';
  import { navigate } from '../router';
  import { currentUser } from '../user';
  import { formatRelativeTime } from '../utils/time';
  import MediaOverlay from './MediaOverlay.svelte';
  import RichText from './RichText.svelte';

  let {
    thread,
    onDelete,
    onBookmarkRemoved,
    onPinToggled,
    canPin = false,
  }: {
    thread: ThreadItem;
    onDelete?: (id: string) => void;
    onBookmarkRemoved?: (id: string) => void;
    onPinToggled?: (id: string, isPinned: boolean) => void;
    canPin?: boolean;
  } = $props();

  let showMenu = $state(false);
  let isDeleting = $state(false);
  let isPinning = $state(false);
  let isInteracting = $state(false);

  let liked = $state(false);
  let likeCount = $state(0);
  let reposted = $state(false);
  let repostCount = $state(0);
  let bookmarked = $state(false);

  let showShareModal = $state(false);
  let shareConvs = $state<Conversation[]>([]);
  let shareUserQuery = $state('');
  let shareUsers = $state<SuggestedUser[]>([]);
  let sendingShare = $state(false);
  let shareSuccess = $state('');
  let shareError = $state('');
  let overlayIndex = $state<number | null>(null);
  let pollState = $derived(thread.poll);
  let votingPoll = $state(false);

  async function handleVotePoll(e: MouseEvent, optionId: string) {
    e.stopPropagation();
    if (!pollState || pollState.votedOptionId || pollState.isExpired || votingPoll) return;
    votingPoll = true;
    try {
      const res = await threadApi.votePoll(thread.id, optionId);
      pollState = res.poll;
    } catch {
      return;
    } finally {
      votingPoll = false;
    }
  }

  async function openShareModal(e: MouseEvent) {
    e.stopPropagation();
    showShareModal = true;
    shareSuccess = '';
    shareError = '';
    shareUserQuery = '';
    shareUsers = [];
    try {
      const res = await messageApi.listConversations();
      shareConvs = res.conversations || [];
    } catch {
      shareConvs = [];
    }
  }

  async function searchShareUsers(q: string) {
    shareUserQuery = q;
    if (!q.trim()) {
      shareUsers = [];
      return;
    }
    try {
      const res = await exploreApi.suggest(q.trim());
      shareUsers = (res.users || []).filter((u) => u.userId !== $currentUser?.userId);
    } catch {
      shareUsers = [];
    }
  }

  async function sendThreadToConversation(convId: string) {
    sendingShare = true;
    shareError = '';
    try {
      await messageApi.sendMessage(convId, {
        sharedThreadId: thread.id,
        clientId: crypto.randomUUID(),
      });
      shareSuccess = 'Thread sent in message!';
      setTimeout(() => {
        showShareModal = false;
      }, 900);
    } catch (err: any) {
      shareError = err.message || 'Failed to send thread';
    } finally {
      sendingShare = false;
    }
  }

  async function sendThreadToUser(userId: string) {
    sendingShare = true;
    shareError = '';
    try {
      const res = await messageApi.createDirect(userId);
      await sendThreadToConversation(res.conversation.id);
    } catch (err: any) {
      shareError = err.message || 'Failed to start chat';
      sendingShare = false;
    }
  }

  function convDisplayName(c: Conversation): string {
    if (c.isGroup) return c.name || 'Group Chat';
    const other = c.participants.find((p) => p.userId !== $currentUser?.userId);
    return other ? `${other.name} (@${other.username})` : 'Direct Chat';
  }

  function replyPermissionLabel(perm?: string): string {
    switch (perm) {
      case 'following':
        return 'Accounts you follow can reply';
      case 'verified':
        return 'Verified accounts can reply';
      case 'only_me':
        return 'Only author can reply';
      default:
        return 'Everyone can reply';
    }
  }

  $effect(() => {
    liked = thread.likedByMe;
    likeCount = thread.likeCount;
    reposted = thread.repostedByMe;
    repostCount = thread.repostCount;
    bookmarked = thread.bookmarkedByMe;
  });

  const isOwner = $derived($currentUser?.userId === thread.userId);
  const displayName = $derived(isOwner && $currentUser?.name ? $currentUser.name : thread.authorName);
  const displayUsername = $derived(isOwner && $currentUser?.username ? $currentUser.username : thread.authorUsername);
  const displayAvatarUrl = $derived(
    isOwner && $currentUser?.profilePictureUrl !== undefined
      ? $currentUser.profilePictureUrl
      : thread.authorAvatarUrl
  );
  const initial = $derived((displayName || 'U').charAt(0).toUpperCase());
  const relativeTime = $derived(formatRelativeTime(thread.createdAt));

  let nowMs = $state(Date.now());
  $effect(() => {
    if (!thread.scheduledAt) return;
    const schedMs = new Date(thread.scheduledAt).getTime();
    if (schedMs <= Date.now()) return;
    const id = setInterval(() => {
      nowMs = Date.now();
    }, 5000);
    return () => clearInterval(id);
  });

  const isScheduledPending = $derived(
    !!thread.scheduledAt && new Date(thread.scheduledAt).getTime() > nowMs
  );
  const scheduledLabel = $derived(
    thread.scheduledAt ? new Date(thread.scheduledAt).toLocaleString() : ''
  );

  function goToDetail(e: MouseEvent) {
    const target = e.target as HTMLElement;
    if (target.closest('button') || target.closest('a') || target.closest('.menu-dropdown')) {
      return;
    }
    navigate(`/thread/${thread.id}`);
  }

  function goToProfile(e: MouseEvent) {
    e.stopPropagation();
    navigate(`/profile?u=${encodeURIComponent(thread.authorUsername)}`);
  }

  async function toggleLike(e: MouseEvent) {
    e.stopPropagation();
    if (isInteracting) return;
    isInteracting = true;

    const previousLiked = liked;
    const previousCount = likeCount;

    liked = !liked;
    likeCount += liked ? 1 : -1;

    try {
      const res = previousLiked
        ? await threadApi.unlike(thread.id)
        : await threadApi.like(thread.id);
      liked = res.likedByMe;
      likeCount = res.likeCount;
    } catch {
      liked = previousLiked;
      likeCount = previousCount;
    } finally {
      isInteracting = false;
    }
  }

  async function toggleRepost(e: MouseEvent) {
    e.stopPropagation();
    if (isInteracting) return;
    isInteracting = true;

    const previousReposted = reposted;
    const previousCount = repostCount;

    reposted = !reposted;
    repostCount += reposted ? 1 : -1;

    try {
      const res = previousReposted
        ? await threadApi.unrepost(thread.id)
        : await threadApi.repost(thread.id);
      reposted = res.repostedByMe;
      repostCount = res.repostCount;
    } catch {
      reposted = previousReposted;
      repostCount = previousCount;
    } finally {
      isInteracting = false;
    }
  }

  async function toggleBookmark(e: MouseEvent) {
    e.stopPropagation();
    if (isInteracting) return;
    isInteracting = true;

    const previousBookmarked = bookmarked;
    bookmarked = !bookmarked;

    try {
      const res = previousBookmarked
        ? await threadApi.unbookmark(thread.id)
        : await threadApi.bookmark(thread.id);
      bookmarked = res.bookmarkedByMe;
      if (!bookmarked && onBookmarkRemoved) {
        onBookmarkRemoved(thread.id);
      }
    } catch {
      bookmarked = previousBookmarked;
    } finally {
      isInteracting = false;
    }
  }

  function toggleMenu(e: MouseEvent) {
    e.stopPropagation();
    showMenu = !showMenu;
  }

  async function handleDelete(e: MouseEvent) {
    e.stopPropagation();
    if (!confirm('Are you sure you want to delete this thread?')) return;

    isDeleting = true;
    try {
      await threadApi.delete(thread.id);
      showMenu = false;
      onDelete?.(thread.id);
    } catch {
      alert('Failed to delete thread. Please try again.');
    } finally {
      isDeleting = false;
    }
  }
  async function handleTogglePin(e: MouseEvent) {
    e.stopPropagation();
    isPinning = true;
    try {
      const res = thread.isPinned
        ? await threadApi.unpin(thread.id)
        : await threadApi.pin(thread.id);
      thread.isPinned = res.isPinned;
      showMenu = false;
      onPinToggled?.(thread.id, res.isPinned);
    } catch {
      alert('Failed to update pin status. Please try again.');
    } finally {
      isPinning = false;
    }
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<article
  class="thread-card"
  class:is-ad={thread.isAd}
  onclick={goToDetail}
>
  {#if thread.isPinned}
    <div class="pinned-header">
      <svg viewBox="0 0 24 24" class="svg-icon xs">
        <path fill="currentColor" d="M16 12V4h1V2H7v2h1v8l-2 2v2h5.2v6h1.6v-6H18v-2l-2-2z" />
      </svg>
      <span>Pinned</span>
    </div>
  {/if}

  {#if thread.repostedByName}
    <div class="repost-header">
      <svg viewBox="0 0 24 24" class="svg-icon xs">
        <path d="M17 1l4 4-4 4" />
        <path d="M3 11V9a4 4 0 0 1 4-4h14" />
        <path d="M7 23l-4-4 4-4" />
        <path d="M21 13v2a4 4 0 0 1-4 4H3" />
      </svg>
      <span>{thread.repostedByName} reposted</span>
    </div>
  {/if}

  {#if thread.isAd}
    <div class="ad-badge-header">
      <span class="ad-label">Sponsored</span>
    </div>
  {/if}

  <div class="card-layout">
    <button type="button" class="avatar-btn" onclick={goToProfile} title={displayName}>
      {#if displayAvatarUrl}
        <img src={displayAvatarUrl} alt="" class="avatar" />
      {:else}
        <div class="avatar fallback">{initial}</div>
      {/if}
    </button>

    <div class="content-col">
      <header class="header">
        <div class="author-info">
          <button type="button" class="name-btn" onclick={goToProfile}>
            <span class="name">{displayName}</span>
            {#if thread.authorIsVerified}
              <span class="verified-badge" title="Verified User">✓</span>
            {/if}
          </button>
          <span class="handle">@{displayUsername}</span>
          <span class="dot">·</span>
          <time class="time">{relativeTime}</time>
        </div>

        {#if isOwner}
          <div class="menu-container">
            <button
              type="button"
              class="icon-btn more-btn"
              aria-label="More options"
              onclick={toggleMenu}
            >
              <svg viewBox="0 0 24 24" class="svg-icon">
                <circle cx="5" cy="12" r="2" />
                <circle cx="12" cy="12" r="2" />
                <circle cx="19" cy="12" r="2" />
              </svg>
            </button>

            {#if showMenu}
              <div class="menu-dropdown">
                {#if canPin}
                  <button
                    type="button"
                    class="menu-item"
                    onclick={handleTogglePin}
                    disabled={isPinning}
                  >
                    <svg viewBox="0 0 24 24" class="svg-icon sm">
                      <path fill="currentColor" d="M16 12V4h1V2H7v2h1v8l-2 2v2h5.2v6h1.6v-6H18v-2l-2-2z" />
                    </svg>
                    <span>{thread.isPinned ? 'Unpin from profile' : 'Pin to your profile'}</span>
                  </button>
                {/if}

                <button
                  type="button"
                  class="menu-item delete"
                  onclick={handleDelete}
                  disabled={isDeleting}
                >
                  <svg viewBox="0 0 24 24" class="svg-icon sm">
                    <path d="M3 6h18 M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6 M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" />
                  </svg>
                  <span>{isDeleting ? 'Deleting...' : 'Delete thread'}</span>
                </button>
              </div>
            {/if}
          </div>
        {/if}
      </header>

      {#if isScheduledPending}
        <div class="scheduled-waiting-banner">
          <span>⏳ Waiting to post · Scheduled for {scheduledLabel}</span>
        </div>
      {/if}

      {#if thread.categories && thread.categories.length > 0}
        <div class="categories-row">
          {#each thread.categories as cat}
            <span class="cat-pill">{cat}</span>
          {/each}
        </div>
      {/if}

      <div class="body-text">
        <RichText text={thread.content} />
      </div>

      {#if thread.media && thread.media.length > 0}
        <div
          class="thread-media-grid"
          class:count-1={thread.media.length === 1}
          class:count-2={thread.media.length === 2}
          class:count-3={thread.media.length === 3}
          class:count-4={thread.media.length >= 4}
        >
          {#each thread.media as item, idx (item.id || item.url)}
            <button
              type="button"
              class="media-tile"
              onclick={(e) => {
                e.stopPropagation();
                overlayIndex = idx;
              }}
              aria-label="Open media"
            >
              {#if item.mediaType === 'video'}
                <video src={item.url} controls class="media-el" onclick={(e) => e.stopPropagation()}>
                  <track kind="captions" />
                </video>
              {:else}
                <img src={item.url} alt="" class="media-el" />
              {/if}
            </button>
          {/each}
        </div>
      {/if}

      {#if pollState}
        {@const showResults = !!pollState.votedOptionId || pollState.isExpired}
        <div class="thread-poll-card" onclick={(e) => e.stopPropagation()} role="presentation">
          {#each pollState.options as opt (opt.id)}
            {#if showResults}
              <div class="poll-result-row" class:voted={pollState.votedOptionId === opt.id}>
                <div class="poll-bar" style={`width: ${Math.round(opt.percentage)}%`}></div>
                <span class="poll-opt-label">
                  {opt.text}
                  {#if pollState.votedOptionId === opt.id}
                    ✓
                  {/if}
                </span>
                <span class="poll-opt-pct">{Math.round(opt.percentage)}%</span>
              </div>
            {:else}
              <button
                type="button"
                class="poll-vote-btn"
                disabled={votingPoll}
                onclick={(e) => handleVotePoll(e, opt.id)}
              >
                {opt.text}
              </button>
            {/if}
          {/each}
          <div class="poll-meta">
            <span>{pollState.totalVotes} {pollState.totalVotes === 1 ? 'vote' : 'votes'}</span>
            <span>·</span>
            <span>{pollState.isExpired ? 'Final results' : 'Poll active'}</span>
          </div>
        </div>
      {/if}

      {#if !thread.isAd}
        <div class="reply-perm-meta">
          <svg viewBox="0 0 24 24" class="svg-icon xs" aria-hidden="true">
            <path d="M12 2a10 10 0 1 0 10 10A10 10 0 0 0 12 2zm0 4a6 6 0 0 1 6 6h-2a4 4 0 0 0-8 0H6a6 6 0 0 1 6-6z" />
          </svg>
          <span>{thread.viewPermission === 'only_me' ? 'Only you can see' : 'Everyone can see'} · {replyPermissionLabel(thread.replyPermission)}</span>
        </div>
      {/if}

      <footer class="actions">
        <button type="button" class="action-btn reply" aria-label="Reply">
          <span class="icon-wrap">
            <svg viewBox="0 0 24 24" class="svg-icon">
              <path d="M21 11.5a8.38 8.38 0 0 1-.9 3.8 8.5 8.5 0 0 1-7.6 4.7 8.38 8.38 0 0 1-3.8-.9L3 21l1.9-5.7a8.38 8.38 0 0 1-.9-3.8 8.5 8.5 0 0 1 4.7-7.6 8.38 8.38 0 0 1 3.8-.9h.5a8.48 8.48 0 0 1 8 8v.5z" />
            </svg>
          </span>
          <span class="count">{thread.replyCount || ''}</span>
        </button>

        <button
          type="button"
          class="action-btn repost"
          class:active={reposted}
          aria-label="Repost"
          onclick={toggleRepost}
        >
          <span class="icon-wrap">
            <svg viewBox="0 0 24 24" class="svg-icon">
              <path d="M17 1l4 4-4 4" />
              <path d="M3 11V9a4 4 0 0 1 4-4h14" />
              <path d="M7 23l-4-4 4-4" />
              <path d="M21 13v2a4 4 0 0 1-4 4H3" />
            </svg>
          </span>
          <span class="count">{repostCount || ''}</span>
        </button>

        <button
          type="button"
          class="action-btn like"
          class:active={liked}
          aria-label="Like"
          onclick={toggleLike}
        >
          <span class="icon-wrap">
            <svg viewBox="0 0 24 24" class="svg-icon" class:filled={liked}>
              <path d="M20.84 4.61a5.5 5.5 0 0 0-7.78 0L12 5.67l-1.06-1.06a5.5 5.5 0 0 0-7.78 7.78l1.06 1.06L12 21.23l7.78-7.78 1.06-1.06a5.5 5.5 0 0 0 0-7.78z" />
            </svg>
          </span>
          <span class="count">{likeCount || ''}</span>
        </button>

        <button
          type="button"
          class="action-btn bookmark"
          class:active={bookmarked}
          aria-label="Bookmark"
          onclick={toggleBookmark}
        >
          <span class="icon-wrap">
            <svg viewBox="0 0 24 24" class="svg-icon" class:filled={bookmarked}>
              <path d="M19 21l-7-5-7 5V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2z" />
            </svg>
          </span>
        </button>

        <button
          type="button"
          class="action-btn share"
          aria-label="Send in Message"
          title="Send in Message"
          onclick={openShareModal}
        >
          <span class="icon-wrap">
            <svg viewBox="0 0 24 24" class="svg-icon">
              <path d="M22 2L11 13" />
              <path d="M22 2l-7 20-4-9-9-4 20-7z" />
            </svg>
          </span>
        </button>
      </footer>
    </div>
  </div>
</article>

{#if showShareModal}
  <div class="share-modal-overlay" onclick={() => { showShareModal = false; }} role="presentation">
    <div class="share-modal-card" onclick={(e) => e.stopPropagation()} role="dialog" aria-modal="true">
      <div class="share-modal-head">
        <h4>Send in Message</h4>
        <button type="button" class="btn-close-share" onclick={() => { showShareModal = false; }}>✕</button>
      </div>

      {#if shareError}
        <div class="share-err">{shareError}</div>
      {/if}
      {#if shareSuccess}
        <div class="share-ok">{shareSuccess}</div>
      {/if}

      <input
        type="text"
        class="share-search"
        placeholder="Search user to send..."
        value={shareUserQuery}
        oninput={(e) => searchShareUsers((e.target as HTMLInputElement).value)}
      />

      <div class="share-list">
        {#if shareUsers.length > 0}
          {#each shareUsers as u (u.userId)}
            <button type="button" class="share-item" disabled={sendingShare} onclick={() => sendThreadToUser(u.userId)}>
              <span>{u.name} (@{u.username})</span>
              <span class="send-pill">Send</span>
            </button>
          {/each}
        {:else}
          {#each shareConvs as c (c.id)}
            <button type="button" class="share-item" disabled={sendingShare} onclick={() => sendThreadToConversation(c.id)}>
              <span>{convDisplayName(c)}</span>
              <span class="send-pill">Send</span>
            </button>
          {/each}
        {/if}
      </div>
    </div>
  </div>
{/if}

<style lang="scss">
  .thread-card {
    display: block;
    width: 100%;
    padding: 0.85rem 1rem;
    border-bottom: 1px solid var(--border);
    cursor: pointer;
    text-align: left;
    background: transparent;
    transition: background 0.15s ease;

    &:hover {
      background: rgba(0, 0, 0, 0.02);

      :global([data-theme='dark']) & {
        background: rgba(255, 255, 255, 0.02);
      }
    }

    &.is-ad {
      background: rgba(29, 155, 240, 0.03);
      border-left: 3px solid var(--primary);
    }
  }

  .pinned-header {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    margin-bottom: 0.35rem;
    padding-left: 3.25rem;
    font-size: 0.8rem;
    font-weight: 700;
    color: var(--text-muted);
  }

  .repost-header {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    margin-bottom: 0.35rem;
    padding-left: 3.25rem;
    font-size: 0.8rem;
    font-weight: 700;
    color: var(--text-muted);
  }

  .ad-badge-header {
    display: flex;
    margin-bottom: 0.35rem;
    padding-left: 3.25rem;
  }

  .ad-label {
    font-size: 0.75rem;
    font-weight: 700;
    color: var(--primary);
    text-transform: uppercase;
    letter-spacing: 0.05em;
  }

  .card-layout {
    display: flex;
    gap: 0.75rem;
  }

  .avatar-btn {
    background: none;
    border: none;
    padding: 0;
    cursor: pointer;
    align-self: flex-start;
  }

  .avatar {
    width: 40px;
    height: 40px;
    border-radius: 50%;
    object-fit: cover;
    flex-shrink: 0;

    &.fallback {
      display: grid;
      place-items: center;
      background: var(--primary);
      color: #fff;
      font-weight: 800;
      font-size: 1rem;
    }
  }

  .content-col {
    flex: 1;
    min-width: 0;
  }

  .header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    line-height: 1.25;
    margin-bottom: 0.25rem;
  }

  .author-info {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    flex-wrap: wrap;
    min-width: 0;
  }

  .name-btn {
    background: none;
    border: none;
    padding: 0;
    margin: 0;
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    gap: 0.2rem;
    font-weight: 700;
    color: var(--text);

    &:hover .name {
      text-decoration: underline;
    }
  }

  .name {
    font-size: 0.95rem;
  }

  .verified-badge {
    color: #1d9bf0;
    font-size: 0.85rem;
    font-weight: 900;
  }

  .handle,
  .dot,
  .time {
    color: var(--text-muted);
    font-size: 0.9rem;
  }

  .categories-row {
    display: flex;
    gap: 0.35rem;
    flex-wrap: wrap;
    margin-top: 0.2rem;
    margin-bottom: 0.4rem;
  }

  .cat-pill {
    font-size: 0.75rem;
    padding: 0.15rem 0.5rem;
    border-radius: 999px;
    background: var(--border);
    color: var(--text-muted);
    font-weight: 600;
  }

  .body-text {
    font-size: 0.95rem;
    color: var(--text);
    margin: 0.35rem 0 0.65rem;
    word-break: break-word;
  }

  .reply-perm-meta {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    font-size: 0.78rem;
    color: var(--text-muted);
    margin: 0.2rem 0 0.25rem;
  }

  .actions {
    display: flex;
    justify-content: space-between;
    max-width: 420px;
    margin-top: 0.35rem;
  }

  .action-btn {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    background: none;
    border: none;
    padding: 0.35rem;
    border-radius: 999px;
    color: var(--text-muted);
    cursor: pointer;
    font-size: 0.82rem;
    transition: color 0.15s ease, background 0.15s ease;

    .icon-wrap {
      display: grid;
      place-items: center;
      padding: 0.25rem;
      border-radius: 50%;
    }

    &:hover {
      &.reply {
        color: #1d9bf0;
        .icon-wrap { background: rgba(29, 155, 240, 0.1); }
      }
      &.repost {
        color: #10b981;
        .icon-wrap { background: rgba(16, 185, 129, 0.1); }
      }
      &.like {
        color: #f43f5e;
        .icon-wrap { background: rgba(244, 63, 94, 0.1); }
      }
      &.bookmark {
        color: #1d9bf0;
        .icon-wrap { background: rgba(29, 155, 240, 0.1); }
      }
    }

    &.repost.active {
      color: #10b981;
    }

    &.like.active {
      color: #f43f5e;
    }

    &.bookmark.active {
      color: #1d9bf0;
    }
  }

  .svg-icon {
    width: 18px;
    height: 18px;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;

    &.filled {
      fill: currentColor;
    }

    &.sm {
      width: 16px;
      height: 16px;
    }

    &.xs {
      width: 13px;
      height: 13px;
    }
  }

  .menu-container {
    position: relative;
  }

  .more-btn {
    background: none;
    border: none;
    padding: 0.25rem;
    border-radius: 50%;
    cursor: pointer;
    color: var(--text-muted);

    &:hover {
      background: var(--border);
      color: var(--text);
    }
  }

  .menu-dropdown {
    position: absolute;
    right: 0;
    top: 100%;
    min-width: 160px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 12px;
    box-shadow: 0 4px 16px rgba(0, 0, 0, 0.15);
    z-index: 10;
    overflow: hidden;

    .menu-item {
      width: 100%;
      display: flex;
      align-items: center;
      gap: 0.5rem;
      padding: 0.65rem 0.85rem;
      border: none;
      background: none;
      font-size: 0.85rem;
      font-weight: 600;
      cursor: pointer;
      text-align: left;
      color: var(--text);

      &:hover {
        background: var(--border);
      }

      &.delete {
        color: #ef4444;
      }
    }
  }

  .share-modal-overlay {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.55);
    display: flex;
    align-items: center;
    justify-content: center;
    z-index: 300;
  }

  .share-modal-card {
    width: 90%;
    max-width: 400px;
    background: var(--bg, #111);
    border: 1px solid var(--border);
    border-radius: 14px;
    padding: 1rem;
    display: flex;
    flex-direction: column;
    gap: 0.65rem;
  }

  .share-modal-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    h4 { margin: 0; font-size: 1rem; }
    .btn-close-share { background: none; border: none; color: var(--text); cursor: pointer; }
  }

  .share-search {
    width: 100%;
    padding: 0.5rem 0.75rem;
    border-radius: 8px;
    border: 1px solid var(--border);
    background: transparent;
    color: var(--text);
    box-sizing: border-box;
  }

  .share-list {
    max-height: 220px;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
  }

  .share-item {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 0.5rem 0.65rem;
    border-radius: 8px;
    border: 1px solid var(--border);
    background: none;
    color: var(--text);
    cursor: pointer;
    font-size: 0.85rem;
    .send-pill { color: var(--primary, #1d9bf0); font-weight: 700; }
  }

  .share-err { color: #ef4444; font-size: 0.82rem; }
  .share-ok { color: #10b981; font-size: 0.82rem; }

  .thread-media-grid {
    display: grid;
    gap: 4px;
    margin-top: 0.65rem;
    border-radius: 14px;
    overflow: hidden;
    border: 1px solid var(--border);

    &.count-1 {
      grid-template-columns: 1fr;
      .media-tile { max-height: 420px; }
    }
    &.count-2, &.count-4 {
      grid-template-columns: 1fr 1fr;
      .media-tile { aspect-ratio: 16 / 10; }
    }
    &.count-3 {
      grid-template-columns: 1fr 1fr;
      .media-tile { aspect-ratio: 16 / 10; }
      .media-tile:first-child { grid-row: span 2; aspect-ratio: auto; }
    }
  }

  .media-tile {
    padding: 0;
    border: none;
    background: #000;
    cursor: pointer;
    overflow: hidden;
    display: block;
    width: 100%;
    height: 100%;
  }

  .media-el {
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }

  .thread-poll-card {
    margin-top: 0.65rem;
    display: flex;
    flex-direction: column;
    gap: 0.45rem;
  }

  .poll-vote-btn {
    width: 100%;
    padding: 0.55rem 0.9rem;
    border-radius: 999px;
    border: 1px solid var(--primary, #1d9bf0);
    background: transparent;
    color: var(--primary, #1d9bf0);
    font-weight: 600;
    font-size: 0.9rem;
    cursor: pointer;
    text-align: center;
    &:hover:not(:disabled) {
      background: rgba(29, 155, 240, 0.1);
    }
  }

  .poll-result-row {
    position: relative;
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 0.5rem 0.8rem;
    border-radius: 8px;
    overflow: hidden;
    background: rgba(128, 128, 128, 0.12);
    font-size: 0.9rem;

    &.voted .poll-bar {
      background: rgba(29, 155, 240, 0.35);
    }
  }

  .poll-bar {
    position: absolute;
    left: 0;
    top: 0;
    bottom: 0;
    background: rgba(128, 128, 128, 0.22);
    z-index: 0;
  }

  .poll-opt-label, .poll-opt-pct {
    position: relative;
    z-index: 1;
  }

  .poll-opt-pct {
    font-weight: 700;
  }

  .poll-meta {
    display: flex;
    gap: 0.4rem;
    font-size: 0.8rem;
    color: var(--muted);
  }

  .scheduled-waiting-banner {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.25rem 0.65rem;
    margin-bottom: 0.35rem;
    border-radius: 999px;
    border: 1px dashed var(--primary, #1d9bf0);
    background: rgba(29, 155, 240, 0.08);
    color: var(--primary, #1d9bf0);
    font-size: 0.78rem;
    font-weight: 600;
  }
</style>

{#if overlayIndex !== null && thread.media && thread.media.length > 0}
  <MediaOverlay
    items={thread.media}
    initialIndex={overlayIndex}
    onClose={() => {
      overlayIndex = null;
    }}
  />
{/if}
