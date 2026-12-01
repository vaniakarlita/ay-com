<script lang="ts">
  import { onMount } from "svelte";
  import { navigate } from "./router";
  import {
    userApi,
    exploreApi,
    type UserSuggestion,
    type TrendingHashtag,
  } from "./api";

  let suggestions = $state<UserSuggestion[]>([]);
  let trends = $state<TrendingHashtag[]>([]);
  let loading = $state<boolean>(true);
  let trendsLoading = $state<boolean>(true);
  let followInProgress = $state<Record<string, boolean>>({});

  let searchQuery = $state("");
  let showRecent = $state(false);
  let recentSearches = $state<string[]>([]);

  function loadRecentSearches() {
    try {
      const stored = localStorage.getItem("ay_recent_searches");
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
      const current = recentSearches.filter(
        (s) => s.toLowerCase() !== trimmed.toLowerCase(),
      );
      const updated = [trimmed, ...current].slice(0, 3);
      recentSearches = updated;
      localStorage.setItem("ay_recent_searches", JSON.stringify(updated));
    } catch {
      return;
    }
  }

  function clearRecentSearches() {
    recentSearches = [];
    try {
      localStorage.removeItem("ay_recent_searches");
    } catch {
      return;
    }
  }

  function handleSearchSubmit(e?: Event) {
    if (e) e.preventDefault();
    const term = searchQuery.trim();
    if (!term) return;
    saveRecentSearch(term);
    showRecent = false;
    navigate(`/explore?q=${encodeURIComponent(term)}`);
  }

  function handleRecentClick(term: string) {
    searchQuery = term;
    saveRecentSearch(term);
    showRecent = false;
    navigate(`/explore?q=${encodeURIComponent(term)}`);
  }

  function handleHashtagClick(tag: string) {
    const cleanTag = tag.startsWith("#") ? tag.slice(1) : tag;
    saveRecentSearch("#" + cleanTag);
    navigate(`/explore?hashtag=${encodeURIComponent(cleanTag)}`);
  }

  onMount(async () => {
    loadRecentSearches();

    try {
      suggestions = await userApi.getSuggestions();
    } catch {
      suggestions = [];
    } finally {
      loading = false;
    }

    try {
      const res = await exploreApi.getTrending(5);
      trends = res.trends || [];
    } catch {
      trends = [];
    } finally {
      trendsLoading = false;
    }
  });

  async function toggleFollow(user: UserSuggestion) {
    if (followInProgress[user.id]) return;
    followInProgress = { ...followInProgress, [user.id]: true };

    try {
      if (user.isFollowing) {
        await userApi.unfollow(user.id);
        user.isFollowing = false;
        user.followerCount = Math.max(0, user.followerCount - 1);
      } else {
        await userApi.follow(user.id);
        user.isFollowing = true;
        user.followerCount++;
      }
    } catch {
      return;
    } finally {
      followInProgress = { ...followInProgress, [user.id]: false };
    }
  }
</script>

<div class="stack">
  <div class="search-container">
    <form class="search-bar" onsubmit={handleSearchSubmit}>
      <svg viewBox="0 0 24 24" class="search-icon" aria-hidden="true">
        <path
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          d="m21 21-4.35-4.35M19 11a8 8 0 1 1-16 0 8 8 0 0 1 16 0z"
        />
      </svg>
      <input
        type="text"
        placeholder="Search"
        bind:value={searchQuery}
        onfocus={() => {
          loadRecentSearches();
          showRecent = true;
        }}
        onblur={() =>
          setTimeout(() => {
            showRecent = false;
          }, 200)}
      />
    </form>

    {#if showRecent && recentSearches.length > 0}
      <div class="recent-dropdown">
        <div class="recent-header">
          <span>Recent</span>
          <button
            type="button"
            class="btn-clear"
            onmousedown={clearRecentSearches}>Clear all</button
          >
        </div>
        <div class="recent-list">
          {#each recentSearches as term}
            <button
              type="button"
              class="recent-item"
              onmousedown={() => handleRecentClick(term)}
            >
              <svg
                viewBox="0 0 24 24"
                class="recent-item-icon"
                aria-hidden="true"
              >
                <path
                  fill="none"
                  stroke="currentColor"
                  stroke-width="2"
                  stroke-linecap="round"
                  stroke-linejoin="round"
                  d="m21 21-4.35-4.35M19 11a8 8 0 1 1-16 0 8 8 0 0 1 16 0z"
                />
              </svg>
              <span class="recent-text">{term}</span>
            </button>
          {/each}
        </div>
      </div>
    {/if}
  </div>

  <section class="card">
    <h2>What's happening</h2>
    {#if trendsLoading}
      <p class="muted">Loading trending topics...</p>
    {:else if trends.length === 0}
      <p class="muted">No trending hashtags yet.</p>
    {:else}
      <div class="trends-list">
        {#each trends as t}
          <button
            type="button"
            class="trend-item"
            onclick={() => handleHashtagClick(t.hashtag)}
          >
            <span class="trend-category">Trending</span>
            <span class="trend-tag">#{t.hashtag}</span>
            <span class="trend-count"
              >{t.count} {t.count === 1 ? "post" : "posts"}</span
            >
          </button>
        {/each}
      </div>
    {/if}
  </section>

  <section class="card">
    <h2>Subscribe to Premium</h2>
    <p class="muted">Get a blue checkmark next to your name.</p>
    <button
      class="btn btn-primary"
      type="button"
      onclick={() => navigate("/premium")}
    >
      Subscribe
    </button>
  </section>

  <section class="card">
    <h2>Who to follow</h2>
    {#if loading}
      <p class="muted">Loading recommendations...</p>
    {:else if suggestions.length === 0}
      <p class="muted">No suggestions available.</p>
    {:else}
      <div class="suggestions-list">
        {#each suggestions as user (user.id)}
          <div class="suggestion-item">
            <button
              type="button"
              class="user-link"
              onclick={() => navigate(`/profile/${user.username}`)}
            >
              <div class="avatar">
                {#if user.profilePictureUrl}
                  <img src={user.profilePictureUrl} alt={user.name} />
                {:else}
                  <div class="avatar-fallback">
                    {user.name.charAt(0).toUpperCase()}
                  </div>
                {/if}
              </div>
              <div class="info">
                <span class="name">{user.name}</span>
                <span class="username">@{user.username}</span>
              </div>
            </button>
            <button
              type="button"
              class="btn-follow"
              class:following={user.isFollowing}
              disabled={followInProgress[user.id]}
              onclick={() => toggleFollow(user)}
            >
              {user.isFollowing ? "Following" : "Follow"}
            </button>
          </div>
        {/each}
      </div>
    {/if}
  </section>
</div>

<style lang="scss">
  .stack {
    display: flex;
    flex-direction: column;
    gap: 1rem;
    padding: 1rem;
  }

  .search-container {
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
  }

  .recent-dropdown {
    position: absolute;
    top: calc(100% + 0.5rem);
    left: 0;
    right: 0;
    background-color: var(--bg);
    border: 1px solid var(--border);
    border-radius: 16px;
    box-shadow: 0 4px 16px rgba(0, 0, 0, 0.2);
    z-index: 50;
    overflow: hidden;
  }

  .recent-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 0.75rem 1rem 0.5rem;
    font-size: 0.9rem;
    font-weight: 700;
    color: var(--text);

    .btn-clear {
      background: none;
      border: none;
      color: var(--primary, #1d9bf0);
      font-size: 0.85rem;
      font-weight: 600;
      cursor: pointer;

      &:hover {
        text-decoration: underline;
      }
    }
  }

  .recent-list {
    display: flex;
    flex-direction: column;
  }

  .recent-item {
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

    .recent-item-icon {
      width: 16px;
      height: 16px;
      color: var(--text-muted);
      flex-shrink: 0;
    }

    .recent-text {
      font-size: 0.95rem;
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }
  }

  .card {
    border: 1px solid var(--border);
    border-radius: 16px;
    padding: 1rem;
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }
  h2 {
    margin: 0;
    font-size: 1.1rem;
  }
  .muted {
    margin: 0;
    font-size: 0.9rem;
    color: var(--text-muted);
  }
  .btn-primary {
    background-color: var(--primary, #1d9bf0);
    color: #fff;
    border: none;
    border-radius: 9999px;
    padding: 0.55rem 1rem;
    font-weight: 700;
    cursor: pointer;

    &:hover {
      opacity: 0.9;
    }
  }

  .trends-list {
    display: flex;
    flex-direction: column;
  }

  .trend-item {
    display: flex;
    flex-direction: column;
    gap: 0.15rem;
    padding: 0.5rem 0;
    background: none;
    border: none;
    text-align: left;
    cursor: pointer;
    color: inherit;
    transition: opacity 0.15s ease;

    &:hover {
      opacity: 0.8;
    }

    .trend-category {
      font-size: 0.75rem;
      color: var(--text-muted);
    }

    .trend-tag {
      font-size: 0.95rem;
      font-weight: 700;
      color: var(--text);
    }

    .trend-count {
      font-size: 0.8rem;
      color: var(--text-muted);
    }
  }

  .suggestions-list {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }

  .suggestion-item {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
  }

  .user-link {
    background: none;
    border: none;
    padding: 0;
    display: flex;
    align-items: center;
    gap: 0.6rem;
    cursor: pointer;
    text-align: left;
    color: inherit;
    flex: 1;
    min-width: 0;
  }

  .avatar {
    width: 36px;
    height: 36px;
    border-radius: 50%;
    overflow: hidden;
    flex-shrink: 0;
    background-color: var(--border);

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
    font-weight: 600;
    color: var(--text-muted);
    font-size: 0.9rem;
  }

  .info {
    display: flex;
    flex-direction: column;
    min-width: 0;

    .name {
      font-weight: 600;
      font-size: 0.9rem;
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }

    .username {
      font-size: 0.8rem;
      color: var(--text-muted);
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }
  }

  .btn-follow {
    border-radius: 9999px;
    padding: 0.35rem 0.85rem;
    font-size: 0.85rem;
    font-weight: 600;
    cursor: pointer;
    border: 1px solid var(--accent);
    background-color: var(--accent);
    color: #fff;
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
</style>
