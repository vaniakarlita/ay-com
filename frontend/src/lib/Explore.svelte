<script lang="ts">
  import { onMount } from 'svelte';
  import { SvelteURLSearchParams } from 'svelte/reactivity';
  import { query, navigate } from './router';
  import { communityApi, exploreApi, threadApi, userApi, type CommunityItem, type TrendingHashtag, type SuggestedUser, type SearchPerson, type ThreadItem, type CategoryItem } from './api';
  import ThreadCard from './components/ThreadCard.svelte';

  let searchTerm = $state('');
  let activeTab = $state<'top' | 'latest' | 'people' | 'media' | 'communities'>('top');
  let activeFilter = $state<'everyone' | 'following' | 'verified'>('everyone');
  let selectedCategory = $state('');

  let trending = $state<TrendingHashtag[]>([]);
  let trendingLoading = $state(true);
  let categories = $state<CategoryItem[]>([]);

  let recentSearches = $state<string[]>([]);
  let showRecent = $state(false);

  let suggestions = $state<SuggestedUser[]>([]);
  let showSuggestions = $state(false);
  let suggestAbort: AbortController | null = null;
  let debounceTimer: ReturnType<typeof setTimeout> | null = null;

  let searchLoading = $state(false);
  let topPeople = $state<SearchPerson[]>([]);
  let threads = $state<ThreadItem[]>([]);
  let people = $state<SearchPerson[]>([]);
  let mediaThreads = $state<ThreadItem[]>([]);

  let nextCursor = $state('');
  let hasMore = $state(false);
  let loadingMore = $state(false);

  let peoplePage = $state(1);
  let peopleLimit = $state<25 | 30 | 35>(25);
  let peopleHasMore = $state(false);

  let communities = $state<CommunityItem[]>([]);
  let commPage = $state(1);
  let commLimit = $state<25 | 30 | 35>(25);
  let commHasMore = $state(false);
  let joiningComm = $state<Record<string, boolean>>({});

  let followLoading = $state<Record<string, boolean>>({});

  function loadRecentSearches() {
    try {
      const stored = localStorage.getItem('ay_recent_searches');
      if (stored) {
        recentSearches = JSON.parse(stored).slice(0, 3);
      } else {
        recentSearches = [];
      }
    } catch {
      recentSearches = [];
    }
  }

  function saveRecentSearch(term: string) {
    const trimmed = term.trim();
    if (!trimmed) return;
    try {
      const current = recentSearches.filter((s) => s.toLowerCase() !== trimmed.toLowerCase());
      const updated = [trimmed, ...current].slice(0, 3);
      recentSearches = updated;
      localStorage.setItem('ay_recent_searches', JSON.stringify(updated));
    } catch {
      return;
    }
  }

  function clearRecentSearches() {
    recentSearches = [];
    try {
      localStorage.removeItem('ay_recent_searches');
    } catch {
      return;
    }
  }

  function parseQueryParams() {
    const sp = new URLSearchParams($query);
    const qParam = sp.get('q') || '';
    const hashParam = sp.get('hashtag') || '';
    const tabParam = sp.get('tab') as any;

    if (hashParam) {
      searchTerm = '#' + hashParam;
    } else if (qParam) {
      searchTerm = qParam;
    } else {
      searchTerm = '';
    }

    if (tabParam && ['top', 'latest', 'people', 'media', 'communities'].includes(tabParam)) {
      activeTab = tabParam;
    }

    if (searchTerm) {
      executeSearch();
    }
  }

  onMount(async () => {
    loadRecentSearches();

    try {
      const [trendsRes, catRes] = await Promise.all([
        exploreApi.getTrending(10),
        threadApi.categories(),
      ]);
      trending = trendsRes.trends || [];
      categories = catRes || [];
    } catch {
      trending = [];
    } finally {
      trendingLoading = false;
    }

    parseQueryParams();
  });

  let lastSeenQuery = '';
  $effect(() => {
    const currentQ = $query;
    if (currentQ !== lastSeenQuery) {
      lastSeenQuery = currentQ;
      parseQueryParams();
    }
  });

  function handleInput(e: Event) {
    const target = e.target as HTMLInputElement;
    searchTerm = target.value;

    if (debounceTimer) clearTimeout(debounceTimer);
    if (suggestAbort) {
      suggestAbort.abort();
      suggestAbort = null;
    }

    const trimmed = searchTerm.trim();
    if (!trimmed || trimmed.startsWith('#')) {
      suggestions = [];
      showSuggestions = false;
      return;
    }

    debounceTimer = setTimeout(async () => {
      suggestAbort = new AbortController();
      try {
        const res = await exploreApi.suggest(trimmed);
        suggestions = res.users || [];
        showSuggestions = suggestions.length > 0;
      } catch {
        suggestions = [];
        showSuggestions = false;
      }
    }, 300);
  }

  function handleSearchSubmit(e?: Event) {
    if (e) e.preventDefault();
    showRecent = false;
    showSuggestions = false;
    const trimmed = searchTerm.trim();
    if (!trimmed) return;

    saveRecentSearch(trimmed);
    updateURLParams();
    executeSearch();
  }

  function selectRecent(term: string) {
    searchTerm = term;
    saveRecentSearch(term);
    showRecent = false;
    updateURLParams();
    executeSearch();
  }

  function selectHashtag(tag: string) {
    const clean = tag.startsWith('#') ? tag.slice(1) : tag;
    searchTerm = '#' + clean;
    saveRecentSearch('#' + clean);
    activeTab = 'top';
    updateURLParams();
    executeSearch();
  }

  function selectUserSuggestion(user: SuggestedUser) {
    showSuggestions = false;
    saveRecentSearch(user.username);
    navigate(`/profile/${user.username}`);
  }

  function updateURLParams() {
    const sp = new SvelteURLSearchParams();
    const trimmed = searchTerm.trim();
    if (trimmed.startsWith('#')) {
      sp.set('hashtag', trimmed.slice(1));
    } else if (trimmed) {
      sp.set('q', trimmed);
    }
    if (activeTab !== 'top') {
      sp.set('tab', activeTab);
    }
    navigate(`/explore?${sp.toString()}`, true);
  }

  async function executeSearch() {
    const trimmed = searchTerm.trim();
    if (!trimmed) return;

    searchLoading = true;
    nextCursor = '';
    hasMore = false;

    let qParam = '';
    let hashParam = '';
    if (trimmed.startsWith('#')) {
      hashParam = trimmed.slice(1);
    } else {
      qParam = trimmed;
    }

    try {
      if (activeTab === 'communities') {
        const res = await communityApi.list({
          q: trimmed,
          category: selectedCategory || undefined,
          page: commPage,
          limit: commLimit,
        });
        communities = res.communities || [];
        commHasMore = !!res.hasMore;
        searchLoading = false;
        return;
      }

      const res = await exploreApi.search({
        q: qParam,
        hashtag: hashParam,
        tab: activeTab,
        filter: activeFilter,
        category: selectedCategory,
        limit: activeTab === 'people' ? peopleLimit : 20,
        page: activeTab === 'people' ? peoplePage : undefined,
      });

      if (activeTab === 'top') {
        topPeople = res.people || [];
        threads = res.threads || [];
        nextCursor = res.nextCursor || '';
        hasMore = !!res.hasMore;
      } else if (activeTab === 'latest') {
        threads = res.threads || [];
        nextCursor = res.nextCursor || '';
        hasMore = !!res.hasMore;
      } else if (activeTab === 'people') {
        people = res.people || [];
        peopleHasMore = !!res.hasMore;
      } else if (activeTab === 'media') {
        mediaThreads = res.threads || [];
        nextCursor = res.nextCursor || '';
        hasMore = !!res.hasMore;
      }
    } catch {
      topPeople = [];
      threads = [];
      people = [];
      mediaThreads = [];
    } finally {
      searchLoading = false;
    }
  }

  async function loadMore() {
    if (loadingMore || !hasMore || !nextCursor || activeTab === 'communities') return;
    loadingMore = true;

    const trimmed = searchTerm.trim();
    let qParam = '';
    let hashParam = '';
    if (trimmed.startsWith('#')) hashParam = trimmed.slice(1);
    else qParam = trimmed;

    try {
      const res = await exploreApi.search({
        q: qParam,
        hashtag: hashParam,
        tab: activeTab,
        filter: activeFilter,
        category: selectedCategory,
        cursor: nextCursor,
      });

      if (activeTab === 'media') {
        mediaThreads = [...mediaThreads, ...(res.threads || [])];
      } else {
        threads = [...threads, ...(res.threads || [])];
      }
      nextCursor = res.nextCursor || '';
      hasMore = !!res.hasMore;
    } catch {
      hasMore = false;
    } finally {
      loadingMore = false;
    }
  }

  function changeTab(tab: 'top' | 'latest' | 'people' | 'media' | 'communities') {
    activeTab = tab;
    updateURLParams();
    executeSearch();
  }

  function handleCommPageChange(newPage: number) {
    if (newPage < 1) return;
    commPage = newPage;
    executeSearch();
  }

  function handleCommLimitChange(e: Event) {
    const val = parseInt((e.target as HTMLSelectElement).value, 10) as 25 | 30 | 35;
    commLimit = val;
    commPage = 1;
    executeSearch();
  }

  async function requestJoinCommunity(c: CommunityItem) {
    if (joiningComm[c.id]) return;
    joiningComm = { ...joiningComm, [c.id]: true };
    try {
      await communityApi.join(c.id);
      c.my_status = 'pending';
    } catch {
      return;
    } finally {
      joiningComm = { ...joiningComm, [c.id]: false };
    }
  }

  function changeFilter(f: 'everyone' | 'following' | 'verified') {
    activeFilter = f;
    executeSearch();
  }

  function changeCategory(cat: string) {
    selectedCategory = selectedCategory === cat ? '' : cat;
    executeSearch();
  }

  function handlePageChange(newPage: number) {
    if (newPage < 1) return;
    peoplePage = newPage;
    executeSearch();
  }

  function handleLimitChange(e: Event) {
    const val = parseInt((e.target as HTMLSelectElement).value, 10) as 25 | 30 | 35;
    peopleLimit = val;
    peoplePage = 1;
    executeSearch();
  }

  async function toggleFollowPerson(p: SearchPerson) {
    if (followLoading[p.userId]) return;
    followLoading = { ...followLoading, [p.userId]: true };

    try {
      if (p.isFollowing) {
        await userApi.unfollow(p.userId);
        p.isFollowing = false;
      } else {
        await userApi.follow(p.userId);
        p.isFollowing = true;
      }
    } catch {
      return;
    } finally {
      followLoading = { ...followLoading, [p.userId]: false };
    }
  }
</script>

<div class="explore-page">
  <header class="explore-header">
    <div class="search-wrapper">
      <form class="search-bar" onsubmit={handleSearchSubmit}>
        <svg viewBox="0 0 24 24" class="search-icon" aria-hidden="true">
          <path fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="m21 21-4.35-4.35M19 11a8 8 0 1 1-16 0 8 8 0 0 1 16 0z" />
        </svg>
        <input
          type="text"
          placeholder="Search AY.com"
          bind:value={searchTerm}
          oninput={handleInput}
          onfocus={() => {
            loadRecentSearches();
            if (!searchTerm.trim()) showRecent = true;
          }}
          onblur={() => setTimeout(() => { showRecent = false; showSuggestions = false; }, 200)}
        />
        {#if searchTerm}
          <button
            type="button"
            class="btn-clear-input"
            onclick={() => {
              searchTerm = '';
              showSuggestions = false;
              navigate('/explore', true);
            }}
          >
            ✕
          </button>
        {/if}
      </form>

      {#if showRecent && recentSearches.length > 0}
        <div class="dropdown recent-dropdown">
          <div class="dropdown-header">
            <span>Recent searches</span>
            <button type="button" class="btn-text" onmousedown={clearRecentSearches}>Clear all</button>
          </div>
          {#each recentSearches as term}
            <button type="button" class="dropdown-item" onmousedown={() => selectRecent(term)}>
              <svg viewBox="0 0 24 24" class="item-icon" aria-hidden="true">
                <path fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="m21 21-4.35-4.35M19 11a8 8 0 1 1-16 0 8 8 0 0 1 16 0z" />
              </svg>
              <span>{term}</span>
            </button>
          {/each}
        </div>
      {/if}

      {#if showSuggestions && suggestions.length > 0}
        <div class="dropdown suggestions-dropdown">
          <div class="dropdown-header">
            <span>Recommended people</span>
          </div>
          {#each suggestions as user}
            <button type="button" class="dropdown-item user-item" onmousedown={() => selectUserSuggestion(user)}>
              <div class="avatar-sm">
                {#if user.avatarUrl}
                  <img src={user.avatarUrl} alt={user.name} />
                {:else}
                  <div class="avatar-fallback">{user.name.charAt(0).toUpperCase()}</div>
                {/if}
              </div>
              <div class="user-meta">
                <div class="name-row">
                  <span class="user-name">{user.name}</span>
                  {#if user.isVerified}
                    <svg viewBox="0 0 24 24" class="verified-badge" aria-label="Verified">
                      <path fill="currentColor" d="m9 16.2-3.5-3.5 1.4-1.4L9 13.4l7.1-7.1 1.4 1.4L9 16.2z"/>
                    </svg>
                  {/if}
                </div>
                <span class="user-handle">@{user.username}</span>
              </div>
            </button>
          {/each}
        </div>
      {/if}
    </div>

    {#if searchTerm.trim()}
      <div class="filter-controls">
        <div class="filter-dropdown-wrapper">
          <label for="filter-select" class="visually-hidden">Filter</label>
          <select
            id="filter-select"
            class="filter-select"
            value={activeFilter}
            onchange={(e) => changeFilter((e.target as HTMLSelectElement).value as any)}
          >
            <option value="everyone">Everyone</option>
            <option value="following">People you follow</option>
            <option value="verified">Verified accounts only</option>
          </select>
        </div>

        {#if categories.length > 0}
          <div class="categories-chips">
            {#each categories as cat}
              <button
                type="button"
                class="chip"
                class:active={selectedCategory === cat.name}
                onclick={() => changeCategory(cat.name)}
              >
                {cat.name}
              </button>
            {/each}
          </div>
        {/if}
      </div>

      <nav class="explore-tabs" aria-label="Search tabs">
        <button
          type="button"
          class="tab"
          class:active={activeTab === 'top'}
          onclick={() => changeTab('top')}
        >
          Top
        </button>
        <button
          type="button"
          class="tab"
          class:active={activeTab === 'latest'}
          onclick={() => changeTab('latest')}
        >
          Latest
        </button>
        <button
          type="button"
          class="tab"
          class:active={activeTab === 'people'}
          onclick={() => changeTab('people')}
        >
          People
        </button>
        <button
          type="button"
          class="tab"
          class:active={activeTab === 'media'}
          onclick={() => changeTab('media')}
        >
          Media
        </button>
        <button
          type="button"
          class="tab"
          class:active={activeTab === 'communities'}
          onclick={() => changeTab('communities')}
        >
          Communities
        </button>
      </nav>
    {/if}
  </header>

  <main class="explore-content">
    {#if !searchTerm.trim()}
      <section class="trending-section">
        <h2 class="section-title">Trends for you</h2>
        {#if trendingLoading}
          <div class="skeleton-list">
            <div class="skeleton-card"></div>
            <div class="skeleton-card"></div>
            <div class="skeleton-card"></div>
          </div>
        {:else if trending.length === 0}
          <p class="muted-text">No trending hashtags yet. Be the first to start a conversation!</p>
        {:else}
          <div class="trending-grid">
            {#each trending as t}
              <button type="button" class="trend-card" onclick={() => selectHashtag(t.hashtag)}>
                <span class="trend-label">Trending</span>
                <span class="trend-tag">#{t.hashtag}</span>
                <span class="trend-count">{t.count} {t.count === 1 ? 'post' : 'posts'}</span>
              </button>
            {/each}
          </div>
        {/if}
      </section>
    {:else if searchLoading}
      <div class="skeleton-list">
        <div class="skeleton-card"></div>
        <div class="skeleton-card"></div>
        <div class="skeleton-card"></div>
      </div>
    {:else}
      {#if activeTab === 'top'}
        {#if topPeople.length > 0}
          <section class="top-people-section">
            <div class="section-header">
              <h3>People</h3>
              <button type="button" class="btn-text" onclick={() => changeTab('people')}>View all</button>
            </div>
            <div class="people-cards">
              {#each topPeople as p}
                <div class="person-card">
                  <button type="button" class="person-info" onclick={() => navigate(`/profile/${p.username}`)}>
                    <div class="avatar-md">
                      {#if p.avatarUrl}
                        <img src={p.avatarUrl} alt={p.name} />
                      {:else}
                        <div class="avatar-fallback">{p.name.charAt(0).toUpperCase()}</div>
                      {/if}
                    </div>
                    <div class="person-details">
                      <div class="name-row">
                        <span class="person-name">{p.name}</span>
                        {#if p.isVerified}
                          <svg viewBox="0 0 24 24" class="verified-badge" aria-label="Verified">
                            <path fill="currentColor" d="m9 16.2-3.5-3.5 1.4-1.4L9 13.4l7.1-7.1 1.4 1.4L9 16.2z"/>
                          </svg>
                        {/if}
                      </div>
                      <span class="person-handle">@{p.username}</span>
                      {#if p.bio}
                        <p class="person-bio">{p.bio}</p>
                      {/if}
                    </div>
                  </button>
                  <button
                    type="button"
                    class="btn-follow"
                    class:following={p.isFollowing}
                    disabled={followLoading[p.userId]}
                    onclick={() => toggleFollowPerson(p)}
                  >
                    {p.isFollowing ? 'Following' : 'Follow'}
                  </button>
                </div>
              {/each}
            </div>
          </section>
        {/if}

        <section class="threads-section">
          {#if threads.length === 0}
            <p class="muted-text">No threads found for "{searchTerm}".</p>
          {:else}
            <div class="threads-list">
              {#each threads as thread (thread.id)}
                <ThreadCard {thread} />
              {/each}
            </div>
            {#if hasMore}
              <div class="load-more-wrap">
                <button type="button" class="btn-load-more" onclick={loadMore} disabled={loadingMore}>
                  {loadingMore ? 'Loading...' : 'Load more'}
                </button>
              </div>
            {/if}
          {/if}
        </section>

      {:else if activeTab === 'latest'}
        <section class="threads-section">
          {#if threads.length === 0}
            <p class="muted-text">No recent threads found.</p>
          {:else}
            <div class="threads-list">
              {#each threads as thread (thread.id)}
                <ThreadCard {thread} />
              {/each}
            </div>
            {#if hasMore}
              <div class="load-more-wrap">
                <button type="button" class="btn-load-more" onclick={loadMore} disabled={loadingMore}>
                  {loadingMore ? 'Loading...' : 'Load more'}
                </button>
              </div>
            {/if}
          {/if}
        </section>

      {:else if activeTab === 'people'}
        <section class="people-tab-section">
          <div class="pagination-bar">
            <div class="page-size-selector">
              <label for="page-size">Per page:</label>
              <select id="page-size" value={peopleLimit} onchange={handleLimitChange}>
                <option value={25}>25</option>
                <option value={30}>30</option>
                <option value={35}>35</option>
              </select>
            </div>
            <div class="page-nav">
              <button
                type="button"
                class="btn-nav"
                disabled={peoplePage <= 1}
                onclick={() => handlePageChange(peoplePage - 1)}
              >
                Previous
              </button>
              <span class="page-indicator">Page {peoplePage}</span>
              <button
                type="button"
                class="btn-nav"
                disabled={!peopleHasMore}
                onclick={() => handlePageChange(peoplePage + 1)}
              >
                Next
              </button>
            </div>
          </div>

          {#if people.length === 0}
            <p class="muted-text">No people found matching "{searchTerm}".</p>
          {:else}
            <div class="people-cards">
              {#each people as p (p.userId)}
                <div class="person-card">
                  <button type="button" class="person-info" onclick={() => navigate(`/profile/${p.username}`)}>
                    <div class="avatar-md">
                      {#if p.avatarUrl}
                        <img src={p.avatarUrl} alt={p.name} />
                      {:else}
                        <div class="avatar-fallback">{p.name.charAt(0).toUpperCase()}</div>
                      {/if}
                    </div>
                    <div class="person-details">
                      <div class="name-row">
                        <span class="person-name">{p.name}</span>
                        {#if p.isVerified}
                          <svg viewBox="0 0 24 24" class="verified-badge" aria-label="Verified">
                            <path fill="currentColor" d="m9 16.2-3.5-3.5 1.4-1.4L9 13.4l7.1-7.1 1.4 1.4L9 16.2z"/>
                          </svg>
                        {/if}
                      </div>
                      <span class="person-handle">@{p.username}</span>
                      {#if p.bio}
                        <p class="person-bio">{p.bio}</p>
                      {/if}
                    </div>
                  </button>
                  <button
                    type="button"
                    class="btn-follow"
                    class:following={p.isFollowing}
                    disabled={followLoading[p.userId]}
                    onclick={() => toggleFollowPerson(p)}
                  >
                    {p.isFollowing ? 'Following' : 'Follow'}
                  </button>
                </div>
              {/each}
            </div>
          {/if}
        </section>

      {:else if activeTab === 'media'}
        <section class="media-tab-section">
          {#if mediaThreads.length === 0}
            <p class="muted-text">No media posts found.</p>
          {:else}
            <div class="media-grid">
              {#each mediaThreads as thread (thread.id)}
                <button
                  type="button"
                  class="media-grid-item"
                  onclick={() => navigate(`/thread/${thread.id}`)}
                >
                  <div class="media-content-preview">
                    <span class="media-author">@{thread.authorUsername}</span>
                    <p class="media-text">{thread.content}</p>
                  </div>
                </button>
              {/each}
            </div>
            {#if hasMore}
              <div class="load-more-wrap">
                <button type="button" class="btn-load-more" onclick={loadMore} disabled={loadingMore}>
                  {loadingMore ? 'Loading...' : 'Load more'}
                </button>
              </div>
            {/if}
          {/if}
        </section>

      {:else if activeTab === 'communities'}
        <section class="communities-tab-section">
          {#if communities.length === 0}
            <p class="muted-text">No communities found for "{searchTerm}".</p>
          {:else}
            <div class="people-cards">
              {#each communities as comm (comm.id)}
                <div class="person-card">
                  <button type="button" class="person-info" onclick={() => navigate(`/communities/${comm.id}`)}>
                    <div class="avatar-md">
                      {#if comm.icon_url}
                        <img src={comm.icon_url} alt={comm.name} />
                      {:else}
                        <div class="avatar-fallback">{comm.name.charAt(0).toUpperCase()}</div>
                      {/if}
                    </div>
                    <div class="person-details">
                      <div class="name-row">
                        <span class="person-name">{comm.name}</span>
                      </div>
                      <span class="person-handle">{comm.member_count} members</span>
                      {#if comm.description}
                        <p class="person-bio">{comm.description}</p>
                      {/if}
                    </div>
                  </button>
                  {#if comm.my_status === 'approved'}
                    <button type="button" class="btn-follow following" onclick={() => navigate(`/communities/${comm.id}`)}>
                      Joined
                    </button>
                  {:else if comm.my_status === 'pending'}
                    <button type="button" class="btn-follow following" disabled>
                      Pending
                    </button>
                  {:else}
                    <button
                      type="button"
                      class="btn-follow"
                      disabled={joiningComm[comm.id]}
                      onclick={() => requestJoinCommunity(comm)}
                    >
                      {joiningComm[comm.id] ? 'Sending...' : 'Request to Join'}
                    </button>
                  {/if}
                </div>
              {/each}
            </div>
            <div class="people-pagination">
              <div class="page-controls">
                <button type="button" class="btn-page" disabled={commPage <= 1} onclick={() => handleCommPageChange(commPage - 1)}>
                  Prev
                </button>
                <span class="page-num">Page {commPage}</span>
                <button type="button" class="btn-page" disabled={!commHasMore} onclick={() => handleCommPageChange(commPage + 1)}>
                  Next
                </button>
              </div>
              <label class="limit-label">
                Show:
                <select value={commLimit} onchange={handleCommLimitChange}>
                  <option value={25}>25</option>
                  <option value={30}>30</option>
                  <option value={35}>35</option>
                </select>
              </label>
            </div>
          {/if}
        </section>
      {/if}
    {/if}
  </main>
</div>

<style lang="scss">
  .explore-page {
    width: 100%;
    min-height: 100vh;
  }

  .explore-header {
    position: sticky;
    top: 0;
    background-color: var(--bg);
    border-bottom: 1px solid var(--border);
    z-index: 40;
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    padding: 0.75rem 1rem 0;
  }

  .search-wrapper {
    position: relative;
    width: 100%;
  }

  .search-bar {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    background-color: rgba(128, 128, 128, 0.12);
    border: 1px solid var(--border);
    border-radius: 9999px;
    padding: 0.6rem 1rem;
    transition: border-color 0.15s ease, background-color 0.15s ease;

    &:focus-within {
      border-color: var(--primary, #1d9bf0);
      background-color: transparent;
    }

    .search-icon {
      width: 18px;
      height: 18px;
      color: var(--text-muted);
      flex-shrink: 0;
    }

    input {
      background: none;
      border: none;
      outline: none;
      color: var(--text);
      font-size: 0.95rem;
      width: 100%;

      &::placeholder {
        color: var(--text-muted);
      }
    }

    .btn-clear-input {
      background: none;
      border: none;
      color: var(--text-muted);
      cursor: pointer;
      font-size: 0.9rem;
      padding: 0;

      &:hover {
        color: var(--text);
      }
    }
  }

  .dropdown {
    position: absolute;
    top: calc(100% + 0.5rem);
    left: 0;
    right: 0;
    background-color: var(--bg);
    border: 1px solid var(--border);
    border-radius: 16px;
    box-shadow: 0 4px 16px rgba(0, 0, 0, 0.25);
    z-index: 50;
    overflow: hidden;
  }

  .dropdown-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 0.75rem 1rem 0.5rem;
    font-size: 0.9rem;
    font-weight: 700;
    color: var(--text);
  }

  .btn-text {
    background: none;
    border: none;
    color: var(--accent);
    font-size: 0.85rem;
    font-weight: 600;
    cursor: pointer;

    &:hover {
      text-decoration: underline;
    }
  }

  .dropdown-item {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding: 0.75rem 1rem;
    background: none;
    border: none;
    width: 100%;
    text-align: left;
    cursor: pointer;
    color: var(--text);
    transition: background-color 0.15s ease;

    &:hover {
      background-color: var(--border);
    }

    .item-icon {
      width: 16px;
      height: 16px;
      color: var(--text-muted);
      flex-shrink: 0;
    }
  }

  .user-item {
    gap: 0.75rem;
  }

  .avatar-sm {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    overflow: hidden;
    background-color: var(--border);
    flex-shrink: 0;

    img {
      width: 100%;
      height: 100%;
      object-fit: cover;
    }
  }

  .avatar-md {
    width: 44px;
    height: 44px;
    border-radius: 50%;
    overflow: hidden;
    background-color: var(--border);
    flex-shrink: 0;

    img {
      width: 100%;
      height: 100%;
      object-fit: cover;
    }
  }

  .avatar-fallback {
    width: 100%;
    height: 100%;
    display: flex;
    align-items: center;
    justify-content: center;
    font-weight: 700;
    color: var(--text-muted);
    font-size: 0.9rem;
  }

  .user-meta, .person-details {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  .name-row {
    display: flex;
    align-items: center;
    gap: 0.25rem;
  }

  .user-name, .person-name {
    font-weight: 700;
    font-size: 0.95rem;
    color: var(--text);
  }

  .verified-badge {
    width: 16px;
    height: 16px;
    color: var(--accent);
    flex-shrink: 0;
  }

  .user-handle, .person-handle {
    font-size: 0.85rem;
    color: var(--text-muted);
  }

  .person-bio {
    margin: 0.25rem 0 0;
    font-size: 0.85rem;
    color: var(--text);
  }

  .filter-controls {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }

  .filter-select {
    padding: 0.35rem 0.75rem;
    border-radius: 9999px;
    border: 1px solid var(--border);
    background-color: var(--bg);
    color: var(--text);
    font-size: 0.85rem;
    cursor: pointer;
  }

  .categories-chips {
    display: flex;
    gap: 0.4rem;
    overflow-x: auto;
    padding-bottom: 0.2rem;
  }

  .chip {
    padding: 0.3rem 0.75rem;
    border-radius: 9999px;
    border: 1px solid var(--border);
    background: none;
    color: var(--text);
    font-size: 0.8rem;
    cursor: pointer;
    white-space: nowrap;
    transition: all 0.15s ease;

    &:hover {
      background-color: var(--border);
    }

    &.active {
      background-color: var(--accent);
      color: #fff;
      border-color: var(--accent);
    }
  }

  .explore-tabs {
    display: flex;
    border-top: 1px solid var(--border);
  }

  .tab {
    flex: 1;
    padding: 0.75rem 0;
    background: none;
    border: none;
    color: var(--text-muted);
    font-weight: 600;
    font-size: 0.95rem;
    cursor: pointer;
    position: relative;
    text-align: center;

    &:hover {
      background-color: rgba(255, 255, 255, 0.03);
      color: var(--text);
    }

    &.active {
      color: var(--text);

      &::after {
        content: '';
        position: absolute;
        bottom: 0;
        left: 25%;
        right: 25%;
        height: 3px;
        background-color: var(--accent);
        border-radius: 9999px;
      }
    }
  }

  .explore-content {
    padding: 1rem;
  }

  .section-title {
    font-size: 1.25rem;
    font-weight: 800;
    margin: 0 0 1rem;
  }

  .trending-grid {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  .trend-card {
    display: flex;
    flex-direction: column;
    gap: 0.2rem;
    padding: 0.85rem 1rem;
    background-color: var(--card-bg, rgba(255, 255, 255, 0.02));
    border: 1px solid var(--border);
    border-radius: 12px;
    text-align: left;
    cursor: pointer;
    color: inherit;
    transition: background-color 0.15s ease;

    &:hover {
      background-color: var(--border);
    }

    .trend-label {
      font-size: 0.75rem;
      color: var(--text-muted);
    }

    .trend-tag {
      font-size: 1.05rem;
      font-weight: 700;
      color: var(--text);
    }

    .trend-count {
      font-size: 0.85rem;
      color: var(--text-muted);
    }
  }

  .top-people-section {
    margin-bottom: 1.5rem;
    border-bottom: 1px solid var(--border);
    padding-bottom: 1rem;

    .section-header {
      display: flex;
      justify-content: space-between;
      align-items: center;
      margin-bottom: 0.75rem;

      h3 {
        margin: 0;
        font-size: 1.1rem;
        font-weight: 700;
      }
    }
  }

  .people-cards {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }

  .person-card {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
    padding: 0.85rem 1rem;
    border: 1px solid var(--border);
    border-radius: 12px;
  }

  .person-info {
    display: flex;
    align-items: flex-start;
    gap: 0.75rem;
    background: none;
    border: none;
    text-align: left;
    color: inherit;
    cursor: pointer;
    flex: 1;
    min-width: 0;
  }

  .btn-follow {
    border-radius: 9999px;
    padding: 0.4rem 1rem;
    font-size: 0.85rem;
    font-weight: 600;
    cursor: pointer;
    border: 1px solid var(--accent);
    background-color: var(--accent);
    color: #fff;
    flex-shrink: 0;
    transition: background-color 0.15s ease;

    &:hover {
      opacity: 0.9;
    }

    &.following {
      background-color: transparent;
      color: var(--text);
      border-color: var(--border);

      &:hover {
        background-color: rgba(239, 68, 68, 0.1);
        color: #ef4444;
        border-color: #ef4444;
      }
    }
  }

  .threads-list {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }

  .pagination-bar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 1rem;
    padding: 0.5rem 0;

    .page-size-selector {
      display: flex;
      align-items: center;
      gap: 0.5rem;
      font-size: 0.85rem;
      color: var(--text-muted);

      select {
        padding: 0.25rem 0.5rem;
        border-radius: 6px;
        border: 1px solid var(--border);
        background: var(--bg);
        color: var(--text);
      }
    }

    .page-nav {
      display: flex;
      align-items: center;
      gap: 0.75rem;

      .page-indicator {
        font-size: 0.85rem;
        font-weight: 600;
      }

      .btn-nav {
        padding: 0.35rem 0.75rem;
        border-radius: 6px;
        border: 1px solid var(--border);
        background: var(--bg);
        color: var(--text);
        cursor: pointer;

        &:disabled {
          opacity: 0.5;
          cursor: not-allowed;
        }

        &:hover:not(:disabled) {
          background-color: var(--border);
        }
      }
    }
  }

  .media-grid {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 0.5rem;

    @media (max-width: 640px) {
      grid-template-columns: repeat(2, 1fr);
    }
  }

  .media-grid-item {
    aspect-ratio: 1;
    background-color: rgba(128, 128, 128, 0.08);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 0.75rem;
    overflow: hidden;
    cursor: pointer;
    text-align: left;
    color: inherit;
    display: flex;
    flex-direction: column;
    transition: transform 0.15s ease, border-color 0.15s ease;

    &:hover {
      border-color: var(--accent);
      transform: scale(1.02);
    }

    .media-author {
      font-size: 0.8rem;
      font-weight: 700;
      color: var(--accent);
    }

    .media-text {
      margin: 0.35rem 0 0;
      font-size: 0.85rem;
      display: -webkit-box;
      -webkit-line-clamp: 4;
      -webkit-box-orient: vertical;
      overflow: hidden;
      color: var(--text);
    }
  }

  .load-more-wrap {
    display: flex;
    justify-content: center;
    padding: 1.5rem 0;
  }

  .btn-load-more {
    padding: 0.5rem 1.5rem;
    border-radius: 9999px;
    border: 1px solid var(--border);
    background: none;
    color: var(--text);
    font-weight: 600;
    cursor: pointer;

    &:hover {
      background-color: var(--border);
    }
  }

  .skeleton-list {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  .skeleton-card {
    height: 80px;
    border-radius: 12px;
    background-color: var(--border);
    opacity: 0.4;
    animation: pulse 1.5s infinite;
  }

  @keyframes pulse {
    0%, 100% { opacity: 0.3; }
    50% { opacity: 0.6; }
  }

  .muted-text {
    color: var(--text-muted);
    font-size: 0.95rem;
    text-align: center;
    padding: 2rem 0;
  }

  .visually-hidden {
    position: absolute;
    width: 1px;
    height: 1px;
    padding: 0;
    margin: -1px;
    overflow: hidden;
    clip: rect(0, 0, 0, 0);
    border: 0;
  }
</style>
