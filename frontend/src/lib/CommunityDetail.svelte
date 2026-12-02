<script lang="ts">
  import { onMount } from 'svelte';
  import { communityApi, threadApi, uploadChatMedia, type CommunityItem, type CommunityMember } from './api';
  import { currentUser } from './user';
  import ThreadCard from './components/ThreadCard.svelte';
  import { navigate } from './router';

  let { communityId }: { communityId: string } = $props();

  let community = $state<CommunityItem | null>(null);
  let activeTab = $state<'top' | 'latest' | 'media' | 'about'>('latest');
  let loading = $state(true);
  let errorMsg = $state('');

  let threads = $state<any[]>([]);
  let loadingThreads = $state(false);
  let nextCursor = $state('');
  let hasMoreThreads = $state(false);

  let newThreadContent = $state('');
  let postMedia = $state<{ url: string; mediaType: string }[]>([]);
  let uploadingMedia = $state(false);
  let mediaError = $state('');
  let mediaInput: HTMLInputElement | undefined = $state();
  let postingThread = $state(false);

  let showMembersModal = $state(false);
  let memberTab = $state<'members' | 'moderators' | 'pending'>('members');
  let membersList = $state<CommunityMember[]>([]);
  let membersPage = $state(1);
  let membersLimit = $state<25 | 30 | 35>(25);
  let membersTotal = $state(0);
  let membersHasMore = $state(false);
  let loadingMembers = $state(false);
  let pendingCount = $state(0);

  let actionLoading = $state(false);

  onMount(() => {
    loadCommunity();
  });

  async function loadPendingCount() {
    try {
      const res = await communityApi.listMembers(communityId, { roleFilter: 'pending', page: 1, limit: 25 });
      pendingCount = res.total || 0;
    } catch {
      pendingCount = 0;
    }
  }

  async function loadCommunity() {
    loading = true;
    errorMsg = '';
    try {
      const res = await communityApi.get(communityId);
      community = res.community;
      if (res.community.my_role === 'owner' || res.community.my_role === 'moderator') {
        loadPendingCount();
      }
      loadThreads();
    } catch (err: any) {
      errorMsg = err.message || 'Failed to load community';
    } finally {
      loading = false;
    }
  }

  async function loadThreads(reset = true) {
    if (activeTab === 'about') return;
    loadingThreads = true;
    try {
      const res = await communityApi.listThreads(communityId, {
        sort: activeTab === 'top' ? 'top' : undefined,
        cursor: reset ? '' : nextCursor,
      });
      if (reset) {
        threads = res.threads || [];
      } else {
        threads = [...threads, ...(res.threads || [])];
      }
      nextCursor = res.nextCursor || '';
      hasMoreThreads = res.hasMore;
    } catch {
      threads = [];
    } finally {
      loadingThreads = false;
    }
  }

  function handleTabChange(tab: 'top' | 'latest' | 'media' | 'about') {
    activeTab = tab;
    loadThreads(true);
  }

  async function handleMediaSelect(e: Event) {
    const input = e.target as HTMLInputElement;
    if (!input.files || input.files.length === 0) return;
    mediaError = '';
    const remaining = 4 - postMedia.length;
    const files = Array.from(input.files).slice(0, remaining);
    uploadingMedia = true;
    try {
      for (const file of files) {
        const uploaded = await uploadChatMedia(file);
        postMedia = [...postMedia, uploaded];
      }
    } catch (err: any) {
      mediaError = err.message || 'Failed to upload media';
    } finally {
      uploadingMedia = false;
      input.value = '';
    }
  }

  function removeMedia(idx: number) {
    postMedia = postMedia.filter((_, i) => i !== idx);
  }

  async function handlePostThread(e: Event) {
    e.preventDefault();
    if (!newThreadContent.trim() && postMedia.length === 0) return;
    postingThread = true;
    mediaError = '';
    try {
      await threadApi.create({
        content: newThreadContent.trim(),
        communityId,
        media: postMedia,
      });
      newThreadContent = '';
      postMedia = [];
      loadThreads(true);
    } catch (err: any) {
      alert(err.message || 'Failed to post in community');
    } finally {
      postingThread = false;
    }
  }

  async function handleJoin() {
    if (!community) return;
    actionLoading = true;
    try {
      await communityApi.join(community.id);
      await loadCommunity();
    } catch (err: any) {
      alert(err.message || 'Failed to join community');
    } finally {
      actionLoading = false;
    }
  }

  function openMembersModal(initialTab: 'members' | 'moderators' | 'pending' = 'members') {
    showMembersModal = true;
    membersPage = 1;
    memberTab = initialTab;
    loadMembers();
  }

  async function loadMembers() {
    loadingMembers = true;
    try {
      const roleFilter = memberTab === 'moderators' ? 'moderators' : memberTab === 'pending' ? 'pending' : 'members';
      const res = await communityApi.listMembers(communityId, {
        roleFilter,
        page: membersPage,
        limit: membersLimit,
      });
      membersList = res.members || [];
      membersTotal = res.total;
      membersHasMore = res.hasMore;
    } catch {
      membersList = [];
    } finally {
      loadingMembers = false;
    }
  }

  async function handleReviewJoin(userId: string, action: 'approve' | 'reject') {
    try {
      await communityApi.reviewJoin(communityId, userId, action);
      loadMembers();
      loadPendingCount();
      loadCommunity();
    } catch (err: any) {
      alert(err.message || 'Review join request failed');
    }
  }

  async function handleUpdateRole(userId: string, role: 'moderator' | 'member') {
    try {
      await communityApi.updateRole(communityId, userId, role);
      loadMembers();
    } catch (err: any) {
      alert(err.message || 'Role update failed');
    }
  }

  const isOwner = $derived(community?.my_role === 'owner');
  const isModerator = $derived(community?.my_role === 'owner' || community?.my_role === 'moderator');
  const isMember = $derived(community?.my_status === 'approved');
</script>

<div class="community-detail-page">
  {#if loading}
    <div class="loading">Loading community...</div>
  {:else if errorMsg}
    <div class="alert alert-error">{errorMsg}</div>
  {:else if community}
    <div class="community-header">
      <div class="banner" style="background-image: url('{community.banner_url || ''}')"></div>
      <div class="header-content">
        <div class="avatar-row">
          {#if community.icon_url}
            <img src={community.icon_url} alt="" class="comm-avatar" />
          {:else}
            <div class="comm-avatar-ph">{community.name.charAt(0).toUpperCase()}</div>
          {/if}

          <div class="header-actions">
            {#if isModerator}
              <button class="btn btn-outline btn-requests" type="button" onclick={() => openMembersModal('pending')}>
                Join Requests
                {#if pendingCount > 0}
                  <span class="req-badge">{pendingCount}</span>
                {/if}
              </button>
            {/if}
            {#if community.my_role}
              <span class="role-badge role-{community.my_role}">{community.my_role}</span>
            {:else if community.my_status === 'pending'}
              <span class="status-badge">Membership Requested</span>
            {:else}
              <button class="btn btn-primary" onclick={handleJoin} disabled={actionLoading}>
                {actionLoading ? 'Joining...' : 'Join Community'}
              </button>
            {/if}
          </div>
        </div>

        <div class="info-row">
          <h1>{community.name}</h1>
          <button class="members-btn" onclick={() => openMembersModal('members')}>
            <strong>{community.member_count}</strong> {community.member_count === 1 ? 'member' : 'members'}
          </button>
          <p class="desc">{community.description}</p>
          <div class="category-pills">
            {#each (community.categories || []) as cat}
              <span class="cat-pill">{cat}</span>
            {/each}
          </div>
        </div>
      </div>

      <div class="tabs-nav">
        <button class="tab" class:active={activeTab === 'latest'} onclick={() => handleTabChange('latest')}>Latest</button>
        <button class="tab" class:active={activeTab === 'top'} onclick={() => handleTabChange('top')}>Top</button>
        <button class="tab" class:active={activeTab === 'media'} onclick={() => handleTabChange('media')}>Media</button>
        <button class="tab" class:active={activeTab === 'about'} onclick={() => handleTabChange('about')}>About</button>
      </div>
    </div>

    {#if activeTab === 'about'}
      <div class="about-card">
        <h3>Community Rules</h3>
        <ol class="rules-list">
          {#each (community.rules || []) as r}
            <li>{r}</li>
          {/each}
        </ol>

        <div class="about-meta">
          <p>Created on: <strong>{new Date(community.created_at).toLocaleDateString()}</strong></p>
        </div>
      </div>
    {:else}
      {#if isMember}
        <form class="post-box" onsubmit={handlePostThread}>
          <textarea
            placeholder="Post something in {community.name}..."
            bind:value={newThreadContent}
            rows="2"
          ></textarea>
          {#if mediaError}
            <p class="media-err">{mediaError}</p>
          {/if}
          {#if postMedia.length > 0}
            <div class="media-preview-grid">
              {#each postMedia as m, idx (m.url)}
                <div class="media-preview-item">
                  {#if m.mediaType === 'video'}
                    <video src={m.url} controls class="media-thumb"></video>
                  {:else}
                    <img src={m.url} alt="" class="media-thumb" />
                  {/if}
                  <button type="button" class="btn-remove-media" onclick={() => removeMedia(idx)} aria-label="Remove media">✕</button>
                </div>
              {/each}
            </div>
          {/if}
          <div class="post-actions">
            <div class="post-tools">
              <button
                type="button"
                class="btn-media-icon"
                onclick={() => mediaInput?.click()}
                disabled={uploadingMedia || postMedia.length >= 4}
                title="Add photo/media"
                aria-label="Add photo or media"
              >
                <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <rect x="3" y="3" width="18" height="18" rx="2" ry="2" />
                  <circle cx="8.5" cy="8.5" r="1.5" />
                  <polyline points="21 15 16 10 5 21" />
                </svg>
                <span>{uploadingMedia ? 'Uploading...' : `Media (${postMedia.length}/4)`}</span>
              </button>
              <input
                type="file"
                accept="image/*,video/*"
                multiple
                bind:this={mediaInput}
                onchange={handleMediaSelect}
                class="hidden-file-input"
              />
            </div>
            <button class="btn btn-sm btn-primary" type="submit" disabled={postingThread || uploadingMedia || (!newThreadContent.trim() && postMedia.length === 0)}>
              {postingThread ? 'Posting...' : 'Post'}
            </button>
          </div>
        </form>
      {/if}

      {#if loadingThreads}
        <div class="loading">Loading threads...</div>
      {:else if threads.length === 0}
        <div class="empty-threads">No threads in this community yet.</div>
      {:else}
        {#each threads as t (t.id)}
          <ThreadCard thread={t} />
        {/each}
      {/if}
    {/if}
  {/if}

  {#if showMembersModal}
    <div class="modal-overlay" onclick={() => { showMembersModal = false; }}>
      <div class="modal-content" onclick={(e) => e.stopPropagation()}>
        <div class="modal-header">
          <h3>Community Members</h3>
          <button class="btn-close" onclick={() => { showMembersModal = false; }}>✕</button>
        </div>

        <div class="modal-tabs">
          <button class="m-tab" class:active={memberTab === 'members'} onclick={() => { memberTab = 'members'; membersPage = 1; loadMembers(); }}>
            Members
          </button>
          <button class="m-tab" class:active={memberTab === 'moderators'} onclick={() => { memberTab = 'moderators'; membersPage = 1; loadMembers(); }}>
            Moderators
          </button>
          {#if isModerator}
            <button class="m-tab" class:active={memberTab === 'pending'} onclick={() => { memberTab = 'pending'; membersPage = 1; loadMembers(); }}>
              Pending Requests
            </button>
          {/if}
        </div>

        <div class="members-list-scroll">
          {#if loadingMembers}
            <div class="loading">Loading members...</div>
          {:else if membersList.length === 0}
            <div class="empty-members">No {memberTab} found.</div>
          {:else}
            {#each membersList as m (m.userId)}
              <div class="member-item">
                <div class="member-user-info" onclick={() => { showMembersModal = false; navigate(`/profile/${m.username}`); }}>
                  {#if m.profilePictureUrl}
                    <img src={m.profilePictureUrl} alt="" class="avatar" />
                  {:else}
                    <div class="avatar-ph">{m.name ? m.name.charAt(0).toUpperCase() : '?'}</div>
                  {/if}
                  <div>
                    <div class="name">{m.name || 'User'}</div>
                    <div class="username">@{m.username}</div>
                  </div>
                </div>

                <div class="member-actions">
                  {#if memberTab === 'pending'}
                    <button class="btn btn-sm btn-primary" onclick={() => handleReviewJoin(m.userId, 'approve')}>Approve</button>
                    <button class="btn btn-sm btn-danger" onclick={() => handleReviewJoin(m.userId, 'reject')}>Reject</button>
                  {:else}
                    <span class="role-tag role-{m.role}">{m.role}</span>
                    {#if isOwner && m.role !== 'owner'}
                      {#if m.role === 'moderator'}
                        <button class="btn btn-sm btn-outline" onclick={() => handleUpdateRole(m.userId, 'member')}>Demote</button>
                      {:else}
                        <button class="btn btn-sm btn-outline" onclick={() => handleUpdateRole(m.userId, 'moderator')}>Promote to Mod</button>
                      {/if}
                    {/if}
                  {/if}
                </div>
              </div>
            {/each}
          {/if}
        </div>

        <div class="modal-pagination">
          <div class="limit-selector">
            <span>Limit:</span>
            <button class="btn-page-size" class:selected={membersLimit === 25} onclick={() => { membersLimit = 25; membersPage = 1; loadMembers(); }}>25</button>
            <button class="btn-page-size" class:selected={membersLimit === 30} onclick={() => { membersLimit = 30; membersPage = 1; loadMembers(); }}>30</button>
            <button class="btn-page-size" class:selected={membersLimit === 35} onclick={() => { membersLimit = 35; membersPage = 1; loadMembers(); }}>35</button>
          </div>
          <div class="page-controls">
            <span>Page {membersPage}</span>
            <button class="btn btn-sm btn-outline" disabled={membersPage <= 1} onclick={() => { membersPage--; loadMembers(); }}>Prev</button>
            <button class="btn btn-sm btn-outline" disabled={!membersHasMore} onclick={() => { membersPage++; loadMembers(); }}>Next</button>
          </div>
        </div>
      </div>
    </div>
  {/if}
</div>

<style>
  .community-detail-page {
    max-width: 680px;
    margin: 0 auto;
    border-left: 1px solid var(--border);
    border-right: 1px solid var(--border);
    min-height: 100vh;
  }
  .banner {
    height: 160px;
    background-size: cover;
    background-position: center;
    background-color: #333;
  }
  .header-content {
    padding: 0 16px 16px;
    position: relative;
    border-bottom: 1px solid var(--border);
  }
  .avatar-row {
    display: flex;
    justify-content: space-between;
    align-items: flex-end;
    margin-top: -40px;
    margin-bottom: 12px;
  }
  .comm-avatar {
    width: 80px;
    height: 80px;
    border-radius: 16px;
    border: 4px solid var(--bg);
    object-fit: cover;
    background: #111;
  }
  .comm-avatar-ph {
    width: 80px;
    height: 80px;
    border-radius: 16px;
    border: 4px solid var(--bg);
    background: var(--primary);
    color: #fff;
    display: flex;
    align-items: center;
    justify-content: center;
    font-size: 32px;
    font-weight: 800;
  }
  .info-row h1 {
    font-size: 22px;
    font-weight: 800;
    margin: 0 0 4px;
  }
  .members-btn {
    background: none;
    border: none;
    color: var(--text-muted, #71767b);
    font-size: 13px;
    cursor: pointer;
    padding: 0;
    margin-bottom: 8px;
  }
  .members-btn:hover {
    text-decoration: underline;
  }
  .desc {
    font-size: 14px;
    margin: 0 0 12px;
    color: var(--text);
  }
  .category-pills {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
  }
  .cat-pill {
    background: rgba(29, 155, 240, 0.1);
    color: var(--primary);
    padding: 2px 10px;
    border-radius: 9999px;
    font-size: 12px;
  }
  .tabs-nav {
    display: flex;
    border-bottom: 1px solid var(--border);
  }
  .tab {
    flex: 1;
    background: none;
    border: none;
    color: var(--text-muted, #71767b);
    padding: 12px;
    font-weight: 700;
    font-size: 14px;
    cursor: pointer;
    border-bottom: 2px solid transparent;
  }
  .tab.active {
    color: var(--text);
    border-bottom-color: var(--primary);
  }
  .post-box {
    padding: 16px;
    border-bottom: 1px solid var(--border);
  }
  .post-box textarea {
    width: 100%;
    background: var(--bg);
    border: 1px solid var(--border);
    color: inherit;
    padding: 10px;
    border-radius: 8px;
    font-size: 14px;
    box-sizing: border-box;
    resize: vertical;
  }
  .post-actions {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-top: 8px;
  }
  .post-tools {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .btn-media-icon {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    background: transparent;
    border: 1px solid var(--border);
    color: var(--primary);
    padding: 5px 12px;
    border-radius: 9999px;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }
  .btn-media-icon:hover:not(:disabled) {
    background: rgba(29, 155, 240, 0.1);
  }
  .btn-media-icon:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }
  .hidden-file-input {
    display: none;
  }
  .media-err {
    margin: 6px 0 0;
    font-size: 12px;
    color: #f4212e;
  }
  .media-preview-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(110px, 1fr));
    gap: 8px;
    margin-top: 10px;
  }
  .media-preview-item {
    position: relative;
    border-radius: 10px;
    overflow: hidden;
    border: 1px solid var(--border);
    aspect-ratio: 16 / 10;
  }
  .media-thumb {
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }
  .btn-remove-media {
    position: absolute;
    top: 4px;
    right: 4px;
    width: 22px;
    height: 22px;
    border-radius: 50%;
    border: none;
    background: rgba(0, 0, 0, 0.7);
    color: #fff;
    font-size: 12px;
    cursor: pointer;
    display: flex;
    align-items: center;
    justify-content: center;
  }
  .about-card {
    padding: 20px;
  }
  .about-card h3 {
    margin: 0 0 12px;
  }
  .rules-list {
    padding-left: 20px;
    line-height: 1.6;
    font-size: 14px;
  }
  .about-meta {
    margin-top: 24px;
    color: var(--text-muted, #71767b);
    font-size: 13px;
  }
  .modal-overlay {
    position: fixed;
    top: 0;
    left: 0;
    right: 0;
    bottom: 0;
    background: rgba(0, 0, 0, 0.6);
    display: flex;
    align-items: center;
    justify-content: center;
    z-index: 9999;
  }
  .modal-content {
    background: var(--bg);
    color: var(--text);
    border: 1px solid var(--border);
    border-radius: 16px;
    width: 90%;
    max-width: 520px;
    max-height: 80vh;
    display: flex;
    flex-direction: column;
    overflow: hidden;
    box-shadow: 0 12px 32px rgba(0, 0, 0, 0.25);
  }
  .modal-header {
    padding: 16px 20px;
    display: flex;
    justify-content: space-between;
    align-items: center;
    border-bottom: 1px solid var(--border);
  }
  .modal-header h3 {
    margin: 0;
    color: var(--text);
  }
  .btn-close {
    background: none;
    border: none;
    color: var(--text-muted);
    font-size: 16px;
    cursor: pointer;
  }
  .btn-close:hover {
    color: var(--text);
  }
  .modal-tabs {
    display: flex;
    border-bottom: 1px solid var(--border);
  }
  .m-tab {
    flex: 1;
    background: none;
    border: none;
    padding: 10px;
    font-size: 13px;
    font-weight: 600;
    color: var(--text-muted);
    cursor: pointer;
    border-bottom: 2px solid transparent;
  }
  .m-tab.active {
    color: var(--text);
    border-bottom-color: var(--primary);
  }
  .members-list-scroll {
    flex: 1;
    overflow-y: auto;
    padding: 12px 16px;
  }
  .member-item {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 10px 0;
    border-bottom: 1px solid var(--border);
  }
  .member-user-info {
    display: flex;
    align-items: center;
    gap: 12px;
    cursor: pointer;
  }
  .avatar {
    width: 36px;
    height: 36px;
    border-radius: 50%;
    object-fit: cover;
  }
  .avatar-ph {
    width: 36px;
    height: 36px;
    border-radius: 50%;
    background: var(--primary);
    color: #fff;
    display: flex;
    align-items: center;
    justify-content: center;
    font-weight: 700;
  }
  .name {
    font-size: 13px;
    font-weight: 700;
  }
  .username {
    font-size: 12px;
    color: var(--text-muted, #71767b);
  }
  .member-actions {
    display: flex;
    gap: 6px;
    align-items: center;
  }
  .role-tag {
    padding: 2px 8px;
    border-radius: 9999px;
    font-size: 11px;
    font-weight: 700;
    text-transform: capitalize;
  }
  .role-owner { background: #ffaa00; color: #000; }
  .role-moderator { background: #a855f7; color: #fff; }
  .role-member { background: #2f3336; color: #aaa; }
  .modal-pagination {
    padding: 12px 16px;
    border-top: 1px solid var(--border);
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: 12px;
    color: var(--text-muted, #71767b);
  }
  .limit-selector {
    display: flex;
    align-items: center;
    gap: 4px;
  }
  .btn-page-size {
    background: none;
    border: 1px solid var(--border);
    color: inherit;
    padding: 2px 6px;
    border-radius: 4px;
    font-size: 11px;
    cursor: pointer;
  }
  .btn-page-size.selected {
    background: var(--primary);
    color: #fff;
  }
  .page-controls {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .header-actions {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .btn-requests {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 6px 12px;
    font-size: 12px;
  }
  .req-badge {
    background: #f4212e;
    color: #fff;
    border-radius: 9999px;
    padding: 1px 6px;
    font-size: 11px;
    font-weight: 700;
    line-height: 1.3;
  }
  .btn {
    padding: 8px 16px;
    border-radius: 9999px;
    font-weight: 700;
    font-size: 13px;
    cursor: pointer;
    border: none;
  }
  .btn-primary {
    background: var(--primary);
    color: #fff;
  }
  .btn-outline {
    background: transparent;
    border: 1px solid var(--border);
    color: var(--text);
  }
  .btn-outline:hover:not(:disabled) {
    background: rgba(113, 118, 123, 0.12);
  }
  .btn-danger {
    background: transparent;
    border: 1px solid #f4212e;
    color: #f4212e;
  }
  .btn-danger:hover:not(:disabled) {
    background: rgba(244, 33, 46, 0.1);
  }
  .btn-sm {
    padding: 4px 10px;
    font-size: 11px;
  }
  .role-badge, .status-badge {
    padding: 6px 14px;
    border-radius: 9999px;
    font-size: 12px;
    font-weight: 700;
    text-transform: capitalize;
  }
  .status-badge {
    background: rgba(113, 118, 123, 0.15);
    color: var(--text-muted);
  }
  .loading, .empty-threads, .empty-members {
    text-align: center;
    padding: 36px 16px;
    color: var(--text-muted, #71767b);
    font-size: 14px;
  }
  .alert-error {
    background: rgba(244, 33, 46, 0.1);
    color: #f4212e;
    padding: 12px;
    border-radius: 8px;
    margin: 16px;
  }
</style>
