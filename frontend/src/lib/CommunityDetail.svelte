<script lang="ts">
  import { onMount } from 'svelte';
  import { communityApi, threadApi, type CommunityItem, type CommunityMember } from './api';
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
  let postingThread = $state(false);

  let showMembersModal = $state(false);
  let memberTab = $state<'members' | 'moderators' | 'pending'>('members');
  let membersList = $state<CommunityMember[]>([]);
  let membersPage = $state(1);
  let membersLimit = $state<25 | 30 | 35>(25);
  let membersTotal = $state(0);
  let membersHasMore = $state(false);
  let loadingMembers = $state(false);

  let actionLoading = $state(false);

  onMount(() => {
    loadCommunity();
  });

  async function loadCommunity() {
    loading = true;
    errorMsg = '';
    try {
      const res = await communityApi.get(communityId);
      community = res.community;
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

  async function handlePostThread(e: Event) {
    e.preventDefault();
    if (!newThreadContent.trim()) return;
    postingThread = true;
    try {
      await threadApi.create({
        content: newThreadContent.trim(),
        communityId,
      });
      newThreadContent = '';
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

  function openMembersModal() {
    showMembersModal = true;
    membersPage = 1;
    memberTab = 'members';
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
          <button class="members-btn" onclick={openMembersModal}>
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
          <div class="post-actions">
            <button class="btn btn-sm btn-primary" type="submit" disabled={postingThread || !newThreadContent.trim()}>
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
                    <button class="btn btn-sm btn-outline" onclick={() => handleReviewJoin(m.userId, 'reject')}>Reject</button>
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
    border-left: 1px solid var(--border-color, #2f3336);
    border-right: 1px solid var(--border-color, #2f3336);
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
    border-bottom: 1px solid var(--border-color, #2f3336);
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
    border: 4px solid var(--bg-body, #000);
    object-fit: cover;
    background: #111;
  }
  .comm-avatar-ph {
    width: 80px;
    height: 80px;
    border-radius: 16px;
    border: 4px solid var(--bg-body, #000);
    background: var(--primary-color, #1d9bf0);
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
    color: var(--text-color, #e7e9ea);
  }
  .category-pills {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
  }
  .cat-pill {
    background: rgba(29, 155, 240, 0.1);
    color: var(--primary-color, #1d9bf0);
    padding: 2px 10px;
    border-radius: 9999px;
    font-size: 12px;
  }
  .tabs-nav {
    display: flex;
    border-bottom: 1px solid var(--border-color, #2f3336);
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
    color: var(--text-color, #fff);
    border-bottom-color: var(--primary-color, #1d9bf0);
  }
  .post-box {
    padding: 16px;
    border-bottom: 1px solid var(--border-color, #2f3336);
  }
  .post-box textarea {
    width: 100%;
    background: var(--bg-input, #000);
    border: 1px solid var(--border-color, #2f3336);
    color: inherit;
    padding: 10px;
    border-radius: 8px;
    font-size: 14px;
    box-sizing: border-box;
    resize: vertical;
  }
  .post-actions {
    display: flex;
    justify-content: flex-end;
    margin-top: 8px;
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
    background: var(--bg-card, #16181c);
    border: 1px solid var(--border-color, #2f3336);
    border-radius: 16px;
    width: 90%;
    max-width: 520px;
    max-height: 80vh;
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }
  .modal-header {
    padding: 16px 20px;
    display: flex;
    justify-content: space-between;
    align-items: center;
    border-bottom: 1px solid var(--border-color, #2f3336);
  }
  .modal-header h3 {
    margin: 0;
  }
  .btn-close {
    background: none;
    border: none;
    color: inherit;
    font-size: 16px;
    cursor: pointer;
  }
  .modal-tabs {
    display: flex;
    border-bottom: 1px solid var(--border-color, #2f3336);
  }
  .m-tab {
    flex: 1;
    background: none;
    border: none;
    padding: 10px;
    font-size: 13px;
    font-weight: 600;
    color: var(--text-muted, #71767b);
    cursor: pointer;
    border-bottom: 2px solid transparent;
  }
  .m-tab.active {
    color: #fff;
    border-bottom-color: var(--primary-color, #1d9bf0);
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
    border-bottom: 1px solid rgba(255, 255, 255, 0.05);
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
    background: var(--primary-color, #1d9bf0);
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
    border-top: 1px solid var(--border-color, #2f3336);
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
    border: 1px solid var(--border-color, #2f3336);
    color: inherit;
    padding: 2px 6px;
    border-radius: 4px;
    font-size: 11px;
    cursor: pointer;
  }
  .btn-page-size.selected {
    background: var(--primary-color, #1d9bf0);
    color: #fff;
  }
  .page-controls {
    display: flex;
    align-items: center;
    gap: 6px;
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
    background: var(--primary-color, #1d9bf0);
    color: #fff;
  }
  .btn-outline {
    background: transparent;
    border: 1px solid var(--border-color, #2f3336);
    color: inherit;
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
    background: #333;
    color: #aaa;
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
