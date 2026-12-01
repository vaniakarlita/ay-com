<script lang="ts">
  import type { ThreadMediaItem } from '../api';

  let {
    items,
    initialIndex = 0,
    onClose,
  }: {
    items: ThreadMediaItem[];
    initialIndex?: number;
    onClose: () => void;
  } = $props();

  let currentIndex = $derived(Math.max(0, Math.min(initialIndex, items.length - 1)));

  const activeItem = $derived(items[currentIndex]);

  function prev(e: Event) {
    e.stopPropagation();
    if (currentIndex > 0) currentIndex -= 1;
  }

  function next(e: Event) {
    e.stopPropagation();
    if (currentIndex < items.length - 1) currentIndex += 1;
  }

  function handleKeyDown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      onClose();
    } else if (e.key === 'ArrowLeft' && currentIndex > 0) {
      currentIndex -= 1;
    } else if (e.key === 'ArrowRight' && currentIndex < items.length - 1) {
      currentIndex += 1;
    }
  }
</script>

<svelte:window onkeydown={handleKeyDown} />

<div class="media-overlay-backdrop" onclick={onClose} role="presentation">
  <button type="button" class="overlay-close" onclick={onClose} aria-label="Close media overlay">
    ✕
  </button>

  {#if items.length > 1}
    <div class="overlay-counter">{currentIndex + 1} / {items.length}</div>
  {/if}

  {#if currentIndex > 0}
    <button type="button" class="overlay-nav prev" onclick={prev} aria-label="Previous media">
      ‹
    </button>
  {/if}

  <div class="overlay-stage" onclick={(e) => e.stopPropagation()} role="dialog" aria-modal="true">
    {#if activeItem}
      {#if activeItem.mediaType === 'video'}
        <video src={activeItem.url} controls autoplay class="overlay-media">
          <track kind="captions" />
        </video>
      {:else}
        <img src={activeItem.url} alt="" class="overlay-media" />
      {/if}
    {/if}
  </div>

  {#if currentIndex < items.length - 1}
    <button type="button" class="overlay-nav next" onclick={next} aria-label="Next media">
      ›
    </button>
  {/if}
</div>

<style lang="scss">
  .media-overlay-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.9);
    display: flex;
    align-items: center;
    justify-content: center;
    z-index: 2000;
    padding: 2rem;
  }

  .overlay-stage {
    max-width: 90vw;
    max-height: 88vh;
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .overlay-media {
    max-width: 90vw;
    max-height: 88vh;
    border-radius: 10px;
    object-fit: contain;
    box-shadow: 0 12px 40px rgba(0, 0, 0, 0.5);
  }

  .overlay-close {
    position: fixed;
    top: 1rem;
    left: 1rem;
    width: 38px;
    height: 38px;
    border-radius: 50%;
    border: none;
    background: rgba(255, 255, 255, 0.16);
    color: #fff;
    font-size: 1.1rem;
    cursor: pointer;
    display: grid;
    place-items: center;

    &:hover {
      background: rgba(255, 255, 255, 0.28);
    }
  }

  .overlay-counter {
    position: fixed;
    top: 1.15rem;
    right: 1.25rem;
    padding: 0.3rem 0.7rem;
    border-radius: 999px;
    background: rgba(0, 0, 0, 0.6);
    color: #fff;
    font-size: 0.85rem;
    font-weight: 600;
  }

  .overlay-nav {
    position: fixed;
    top: 50%;
    transform: translateY(-50%);
    width: 44px;
    height: 44px;
    border-radius: 50%;
    border: none;
    background: rgba(255, 255, 255, 0.16);
    color: #fff;
    font-size: 1.75rem;
    line-height: 1;
    cursor: pointer;
    display: grid;
    place-items: center;

    &.prev {
      left: 1rem;
    }

    &.next {
      right: 1rem;
    }

    &:hover {
      background: rgba(255, 255, 255, 0.28);
    }
  }
</style>
