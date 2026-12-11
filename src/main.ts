import { initLogger } from "./lib/logger";
import { initAnalytics } from "./lib/analytics";
import { initBrandAnimation } from "./lib/brand-animation";
import { initDrawer } from "./lib/drawer";
import { initLazyImages } from "./lib/lazy-images";
import { initFormHandlers } from "./lib/form-handler";
import { initCityAutocomplete, initFormValidation } from "./lib/city-autocomplete";
import { initAdminDashboard } from "./lib/admin-dashboard";
import { initUpload } from "./lib/upload";
import { initProductSlideshow } from "./lib/product-slideshow";

(() => {
  // First, so errors in the modules below are reported
  initLogger();

  initAnalytics();
  initBrandAnimation();
  initDrawer();
  initFormHandlers();
  initCityAutocomplete();
  initFormValidation();
  initLazyImages();
  initProductSlideshow();
  initAdminDashboard();
  initUpload();
})();
