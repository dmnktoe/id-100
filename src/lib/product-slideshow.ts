import Swiper from "swiper";
import { Navigation, Pagination, Autoplay, EffectFade, Keyboard } from "swiper/modules";

export function initProductSlideshow(): void {
  const swiperContainer = document.querySelector<HTMLElement>(".product-slideshow");

  if (!swiperContainer) return;

  new Swiper(".product-slideshow", {
    modules: [Navigation, Pagination, Autoplay, EffectFade, Keyboard],

    loop: true,
    effect: "fade",
    fadeEffect: {
      crossFade: true,
    },
    speed: 800,

    autoplay: {
      delay: 4000,
      disableOnInteraction: false,
      pauseOnMouseEnter: true,
    },

    navigation: {
      nextEl: ".swiper-button-next",
      prevEl: ".swiper-button-prev",
    },

    pagination: {
      el: ".swiper-pagination",
      clickable: true,
      dynamicBullets: true,
    },

    keyboard: {
      enabled: true,
      onlyInViewport: true,
    },

    a11y: {
      prevSlideMessage: "Vorheriges Bild",
      nextSlideMessage: "Nächstes Bild",
      paginationBulletMessage: "Gehe zu Bild {{index}}",
    },
  });
}
