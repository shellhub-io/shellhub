import { QueryClientProvider } from "@tanstack/react-query";
import { ReactQueryDevtools } from "@tanstack/react-query-devtools";
import React from "react";
import ReactDOM from "react-dom/client";
import { BrowserRouter } from "react-router-dom";
import { queryClient } from "./api/queryClient";
import App from "./App";
import { ClipboardProvider } from "./components/common/ClipboardProvider";
import ErrorBoundary from "./components/common/ErrorBoundary";
import { loadConfig } from "./env";
import { adoptCookieChoiceFromUrl } from "./utils/tagManager";
import "./stores/themeStore";
import "./stores/interfaceStore";
import "./api/fetchInterceptors";
import "@xterm/xterm/css/xterm.css";
import "font-logos/assets/font-logos.css";
import "@fontsource/gabarito/500.css";
import "@fontsource/gabarito/600.css";
import "@fontsource-variable/figtree/index.css";
import "./index.css";
import "./friendly.css";

void loadConfig().then(() => {
  adoptCookieChoiceFromUrl();
  ReactDOM.createRoot(document.getElementById("root")!).render(
    <React.StrictMode>
      <QueryClientProvider client={queryClient}>
        <ErrorBoundary>
          <ClipboardProvider>
            <BrowserRouter basename="/">
              <App />
            </BrowserRouter>
          </ClipboardProvider>
        </ErrorBoundary>
        <ReactQueryDevtools initialIsOpen={false} />
      </QueryClientProvider>
    </React.StrictMode>,
  );
});
