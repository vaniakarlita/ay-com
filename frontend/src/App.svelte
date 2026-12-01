<script lang="ts">
  import Bookmarks from './lib/Bookmarks.svelte';
  import ForgotPassword from './lib/ForgotPassword.svelte';
  import Home from './lib/Home.svelte';
  import Landing from './lib/Landing.svelte';
  import Login from './lib/Login.svelte';
  import MemberLayout from './lib/MemberLayout.svelte';
  import Placeholder from './lib/Placeholder.svelte';
  import Register from './lib/Register.svelte';
  import ThemeToggle from './lib/ThemeToggle.svelte';
  import ThreadDetail from './lib/ThreadDetail.svelte';
  import Profile from './lib/Profile.svelte';
  import Settings from './lib/Settings.svelte';
  import Explore from './lib/Explore.svelte';
  import Admin from './lib/Admin.svelte';
  import Notifications from './lib/Notifications.svelte';
  import Communities from './lib/Communities.svelte';
  import CreateCommunity from './lib/CreateCommunity.svelte';
  import CommunityDetail from './lib/CommunityDetail.svelte';
  import Messages from './lib/Messages.svelte';
  import Premium from './lib/Premium.svelte';
  import AIChat from './lib/AIChat.svelte';
  import { navigate, path } from './lib/router';
  import { isLoggedIn } from './lib/session';

  const memberPages: Record<string, string> = {
    '/home': 'Home',
    '/explore': 'Explore',
    '/notifications': 'Notifications',
    '/messages': 'Messages',
    '/bookmarks': 'Bookmarks',
    '/communities': 'Communities',
    '/communities/create': 'Create Community',
    '/ai-chat': 'AI Chat',
    '/premium': 'Premium',
    '/profile': 'Profile',
    '/settings': 'Settings',
    '/admin': 'Admin',
  };
  const guestPages = ['/', '/login', '/register', '/forgot-password'];

  const threadMatch = $derived($path.match(/^\/thread\/([a-zA-Z0-9_-]+)$/));
  const isThreadPage = $derived(!!threadMatch);
  const threadId = $derived(threadMatch ? threadMatch[1] : '');

  const profileMatch = $derived($path.match(/^\/profile(?:\/([a-zA-Z0-9_]+))?$/));
  const isProfilePage = $derived(!!profileMatch);
  const profileUsername = $derived(profileMatch && profileMatch[1] ? profileMatch[1] : undefined);

  const communityMatch = $derived($path.match(/^\/communities\/([a-zA-Z0-9_-]+)$/));
  const isCommunityDetailPage = $derived(!!communityMatch && communityMatch[1] !== 'create');
  const communityId = $derived(communityMatch && communityMatch[1] !== 'create' ? communityMatch[1] : '');

  const isMemberPage = $derived($path in memberPages || isThreadPage || isProfilePage || isCommunityDetailPage);
  const current = $derived(isMemberPage ? $path : guestPages.includes($path) ? $path : '/');

  $effect(() => {
    if ($isLoggedIn && !isMemberPage) navigate('/home', true);
    else if (!$isLoggedIn && isMemberPage) navigate('/login', true);
  });
</script>

{#if !isMemberPage}
  <ThemeToggle />
{/if}

{#if isMemberPage}
  {#if $isLoggedIn}
    <MemberLayout>
      {#if isThreadPage}
        <ThreadDetail {threadId} />
      {:else if isProfilePage}
        <Profile username={profileUsername} />
      {:else if isCommunityDetailPage}
        <CommunityDetail {communityId} />
      {:else if current === '/communities/create'}
        <CreateCommunity />
      {:else if current === '/communities'}
        <Communities />
      {:else if current === '/home'}
        <Home />
      {:else if current === '/bookmarks'}
        <Bookmarks />
      {:else if current === '/settings'}
        <Settings />
      {:else if current === '/explore'}
        <Explore />
      {:else if current === '/notifications'}
        <Notifications />
      {:else if current === '/messages'}
        <Messages />
      {:else if current === '/ai-chat'}
        <AIChat />
      {:else if current === '/premium'}
        <Premium />
      {:else if current === '/admin'}
        <Admin />
      {:else}
        <Placeholder title={memberPages[current]} />
      {/if}
    </MemberLayout>
  {/if}
{:else if !$isLoggedIn}
  {#if current === '/register'}
    <Register />
  {:else if current === '/login'}
    <Login />
  {:else if current === '/forgot-password'}
    <ForgotPassword />
  {:else}
    <Landing />
  {/if}
{/if}