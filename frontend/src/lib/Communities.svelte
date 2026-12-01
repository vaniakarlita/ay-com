<script lang="ts">
  import { onMount } from 'svelte';
  import { communityApi, type CommunityItem, type CommunityCategory } from './api';
  import { navigate } from './router';

  let activeTab = $state<'joined' | 'pending' | 'available'>('joined');
  let searchQuery = $state('');
  let selectedCategory = $state('');
  let page = $state(1);
  let limit = $state<25 | 30 | 35>(25);

  let communities = $state<CommunityItem[]>([]);
  let total = $state(0);
  let hasMore = $state(false);
  let loading = $state(false);
  let errorMsg = $state('');

  let categories = $state<CommunityCategory[]>([]);
  let joiningId = $state<string | null>(null);

  onMount(() => {
    loadCategories();
    loadCommunities();
  });

  async function loadCategories() {
    try {
      categories = await communityApi.listCategories();
    } catch {
      categories = [];
    }
  }

  async function loadCommunities() {
    loading = true;
    errorMsg = '';
    try {
      const res = await communityApi.list({
        filter: activeTab,
        q: searchQuery.trim(),
        category: selectedCategory,
        page,
        limit,
      });
      communities = res.communities || [];
      total = res.total;
      hasMore = res.hasMore;
    } catch (err: any) {
      errorMsg = err.message || 'Failed to load communities';
    } finally {
      loading = false;
    }
  }

  function handleTabChange(tab: 'joined' | 'pending' | 'available') {
    activeTab = tab;
    page = 1;
    loadCommunities();
  }

  function handleSearch(e: Event) {
    e.preventDefault();
    page = 1;
    loadCommunities();
  }

  function handleLimitChange(newLimit: 25 | 30 | 35) {
    limit = newLimit;
    page = 1;
    loadCommunities();
  }

  function handlePrevPage() {
    if (page > 1) {
      page--;
      loadCommunities();
    }
  }

  function handleNextPage() {
    if (hasMore) {
      page++;
      loadCommunities();
    }
  }

  async function handleJoin(comm: CommunityItem, e: MouseEvent) {
    e.stopPropagation();
    joiningId = comm.id;
    try {
      await communityApi.join(comm.id);
      await loadCommunities();
    } catch (err: any) {
      alert(err.message || 'Failed to request join');
    } finally {
      joiningId = null;
    }
  }
</script>

<div class="communities-container">
  <div class="header">
    <div class="title-area">
      <h1>Communities</h1>
      <p class="subtitle">Discover, join and build communities with people who share your interests.</p>
    </div>
    <button class="btn btn-primary" onclick={() => navigate('/communities/create')}>
      Create Community
    </button>
  </div>

  <div class="controls-card">
    <form class="search-box" onsubmit={handleSearch}>
      <input
        type="text"
        placeholder="Search communities..."
        bind:value={searchQuery}
        class="input-search"
      />
      <select bind:value={selectedCategory} onchange={() => { page = 1; loadCommunities(); }} class="select-cat">
        <option value="">All Categories</option>
        {#each categories as cat}
          <option value={cat.id}>{cat.name}</option>
        {/each}
      </select>
      <button type="submit" class="btn btn-outline">Search</button>
    </form>

    <div class="tabs">
      <button
        class="tab-btn"
        class:active={activeTab === 'joined'}
        onclick={() => handleTabChange('joined')}
      >
        Joined
      </button>
      <button
        class="tab-btn"
        class:active={activeTab === 'pending'}
        onclick={() => handleTabChange('pending')}
      >
        Pending Requests
      </button>
      <button
        class="tab-btn"
        class:active={activeTab === 'available'}
        onclick={() => handleTabChange('available')}
      >
        Explore & Available
      </button>
    </div>
  </div>

  {#if errorMsg}
    <div class="alert alert-error">{errorMsg}</div>
  {/if}

  {#if loading}
    <div class="loading-state">Loading communities...</div>
  {:else if communities.length === 0}
    <div class="empty-state">
      {#if activeTab === 'joined'}
        <p>You haven't joined any communities yet.</p>
        <button class="btn btn-outline" onclick={() => handleTabChange('available')}>Explore Communities</button>
      {:else if activeTab === 'pending'}
        <p>No pending join requests.</p>
      {:else}
        <p>No communities found matching your search.</p>
      {/if}
    </div>
  {:else}
    <div class="communities-grid">
      {#each communities as c (c.id)}
        <div class="comm-card" onclick={() => navigate(`/communities/${c.id}`)}>
          <div class="banner" style="background-image: url('{c.banner_url || ''}')">
            {#if c.icon_url}
              <img src={c.icon_url} alt="" class="comm-icon" />
            {:else}
              <div class="comm-icon-ph">{c.name.charAt(0).toUpperCase()}</div>
            {/if}
          </div>
          <div class="comm-body">
            <div class="comm-head">
              <h3>{c.name}</h3>
              <span class="member-badge">{c.member_count} {c.member_count === 1 ? 'member' : 'members'}</span>
            </div>
            <p class="comm-desc">{c.description}</p>

            <div class="card-footer">
              <div class="categories-tags">
                {#each (c.categories || []) as catName}
                  <span class="cat-pill">{catName}</span>
                {/each}
              </div>

              {#if c.my_role}
                <span class="role-pill role-{c.my_role}">{c.my_role}</span>
              {:else if c.my_status === 'pending'}
                <span class="status-pill status-pending">Requested</span>
              {:else}
                <button
                  class="btn btn-sm btn-primary"
                  onclick={(e) => handleJoin(c, e)}
                  disabled={joiningId === c.id}
                >
                  {joiningId === c.id ? 'Joining...' : 'Join'}
                </button>
              {/if}
            </div>
          </div>
        </div>
      {/each}
    </div>

    <div class="pagination-bar">
      <div class="limit-selector">
        <span>Items per page:</span>
        <button class="btn-page-size" class:selected={limit === 25} onclick={() => handleLimitChange(25)}>25</button>
        <button class="btn-page-size" class:selected={limit === 30} onclick={() => handleLimitChange(30)}>30</button>
        <button class="btn-page-size" class:selected={limit === 35} onclick={() => handleLimitChange(35)}>35</button>
      </div>

      <div class="page-controls">
        <span class="page-info">Page {page} (Total: {total})</span>
        <button class="btn btn-sm btn-outline" disabled={page <= 1} onclick={handlePrevPage}>Previous</button>
        <button class="btn btn-sm btn-outline" disabled={!hasMore} onclick={handleNextPage}>Next</button>
      </div>
    </div>
  {/if}
</div>

<style>
  .communities-container {
    max-width: 960px;
    margin: 0 auto;
    padding: 24px 16px;
  }
  .header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 24px;
    gap: 16px;
  }
  .title-area h1 {
    font-size: 28px;
    font-weight: 800;
    margin: 0 0 4px 0;
  }
  .subtitle {
    color: var(--text-muted, #71767b);
    margin: 0;
    font-size: 14px;
  }
  .controls-card {
    background: var(--bg-card, rgba(255, 255, 255, 0.04));
    border: 1px solid var(--border-color, #2f3336);
    border-radius: 16px;
    padding: 16px;
    margin-bottom: 24px;
  }
  .search-box {
    display: flex;
    gap: 12px;
    margin-bottom: 16px;
    flex-wrap: wrap;
  }
  .input-search {
    flex: 1;
    min-width: 200px;
    background: var(--bg-input, #000);
    border: 1px solid var(--border-color, #2f3336);
    color: inherit;
    padding: 10px 14px;
    border-radius: 9999px;
    font-size: 14px;
  }
  .select-cat {
    background: var(--bg-input, #000);
    border: 1px solid var(--border-color, #2f3336);
    color: inherit;
    padding: 10px 14px;
    border-radius: 9999px;
    font-size: 14px;
  }
  .tabs {
    display: flex;
    border-bottom: 1px solid var(--border-color, #2f3336);
    gap: 8px;
  }
  .tab-btn {
    background: none;
    border: none;
    color: var(--text-muted, #71767b);
    padding: 10px 16px;
    font-size: 14px;
    font-weight: 600;
    cursor: pointer;
    border-bottom: 2px solid transparent;
  }
  .tab-btn.active {
    color: var(--text-color, #fff);
    border-bottom-color: var(--primary-color, #1d9bf0);
  }
  .communities-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
    gap: 16px;
    margin-bottom: 24px;
  }
  .comm-card {
    background: var(--bg-card, rgba(255, 255, 255, 0.04));
    border: 1px solid var(--border-color, #2f3336);
    border-radius: 16px;
    overflow: hidden;
    cursor: pointer;
    transition: transform 0.15s ease, border-color 0.15s ease;
    display: flex;
    flex-direction: column;
  }
  .comm-card:hover {
    transform: translateY(-2px);
    border-color: var(--primary-color, #1d9bf0);
  }
  .banner {
    height: 96px;
    background-size: cover;
    background-position: center;
    background-color: #333;
    position: relative;
    padding: 0 16px;
  }
  .comm-icon {
    position: absolute;
    bottom: -20px;
    left: 16px;
    width: 52px;
    height: 52px;
    border-radius: 12px;
    border: 3px solid var(--bg-body, #000);
    background: #111;
    object-fit: cover;
  }
  .comm-icon-ph {
    position: absolute;
    bottom: -20px;
    left: 16px;
    width: 52px;
    height: 52px;
    border-radius: 12px;
    border: 3px solid var(--bg-body, #000);
    background: var(--primary-color, #1d9bf0);
    color: #fff;
    display: flex;
    align-items: center;
    justify-content: center;
    font-weight: 700;
    font-size: 20px;
  }
  .comm-body {
    padding: 28px 16px 16px;
    display: flex;
    flex-direction: column;
    flex: 1;
  }
  .comm-head {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    margin-bottom: 8px;
  }
  .comm-head h3 {
    margin: 0;
    font-size: 16px;
    font-weight: 700;
  }
  .member-badge {
    font-size: 12px;
    color: var(--text-muted, #71767b);
  }
  .comm-desc {
    font-size: 13px;
    color: var(--text-muted, #71767b);
    margin: 0 0 16px;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
    flex: 1;
  }
  .card-footer {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-top: auto;
    gap: 8px;
  }
  .categories-tags {
    display: flex;
    gap: 4px;
    flex-wrap: wrap;
  }
  .cat-pill {
    background: rgba(29, 155, 240, 0.1);
    color: var(--primary-color, #1d9bf0);
    padding: 2px 8px;
    border-radius: 9999px;
    font-size: 11px;
    font-weight: 600;
  }
  .role-pill {
    padding: 4px 10px;
    border-radius: 9999px;
    font-size: 11px;
    font-weight: 700;
    text-transform: capitalize;
  }
  .role-owner {
    background: #ffaa00;
    color: #000;
  }
  .role-moderator {
    background: #a855f7;
    color: #fff;
  }
  .role-member {
    background: #2f3336;
    color: #e7e9ea;
  }
  .status-pill {
    padding: 4px 10px;
    border-radius: 9999px;
    font-size: 11px;
    background: #333;
    color: #aaa;
  }
  .pagination-bar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 16px;
    background: var(--bg-card, rgba(255, 255, 255, 0.04));
    border: 1px solid var(--border-color, #2f3336);
    border-radius: 12px;
    flex-wrap: wrap;
    gap: 12px;
  }
  .limit-selector {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 13px;
    color: var(--text-muted, #71767b);
  }
  .btn-page-size {
    background: none;
    border: 1px solid var(--border-color, #2f3336);
    color: inherit;
    padding: 4px 8px;
    border-radius: 6px;
    cursor: pointer;
  }
  .btn-page-size.selected {
    background: var(--primary-color, #1d9bf0);
    color: #fff;
    border-color: var(--primary-color, #1d9bf0);
  }
  .page-controls {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .page-info {
    font-size: 13px;
    color: var(--text-muted, #71767b);
  }
  .loading-state, .empty-state {
    text-align: center;
    padding: 48px 16px;
    color: var(--text-muted, #71767b);
  }
  .btn {
    padding: 10px 18px;
    border-radius: 9999px;
    font-weight: 700;
    font-size: 14px;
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
    padding: 6px 14px;
    font-size: 12px;
  }
  .alert {
    padding: 12px 16px;
    border-radius: 8px;
    margin-bottom: 16px;
  }
  .alert-error {
    background: rgba(244, 33, 46, 0.1);
    color: #f4212e;
    border: 1px solid #f4212e;
  }
</style>
