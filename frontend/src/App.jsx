import { useEffect, useRef, useState, lazy, Suspense } from 'react';
import { BrowserRouter as Router, Routes, Route } from 'react-router-dom';
import { useWorldStore } from './store/useWorldStore';
import { useAppSettings, applyAppSettings } from './store/useAppSettings';
import AppChrome from './components/Sidebar';
import BottomNav from './components/BottomNav';
import SaveBanner from './components/SaveBanner';
import PagesWatcher from './components/PagesWatcher';
import OnboardingModal from './components/OnboardingModal';
import ErrorBoundary from './components/ErrorBoundary';
import { api } from './lib/api';
import { useRouteTransitions, useEdgeSwipeBack } from './lib/nativeFeel';

// Each page is its own chunk. Over Tailscale a chunk fetch is a slow round
// trip, so once the app has settled, every page is fetched in the background
// (light ones first) and later tab switches never wait on the network.
const pageLoaders = {
  Dashboard: () => import('./pages/Dashboard'),
  Characters: () => import('./pages/Characters'),
  Locations: () => import('./pages/Locations'),
  Things: () => import('./pages/Things'),
  Notes: () => import('./pages/Notes'),
  Lore: () => import('./pages/Lore'),
  Factions: () => import('./pages/Factions'),
  Creatures: () => import('./pages/Creatures'),
  Races: () => import('./pages/Races'),
  Stories: () => import('./pages/Stories'),
  StoryEditor: () => import('./pages/StoryEditor'),
  BookDetail: () => import('./pages/BookDetail'),
  EntityWiki: () => import('./pages/EntityWiki'),
  Settings: () => import('./pages/Settings'),
  Trash: () => import('./pages/Trash'),
  Timeline: () => import('./pages/Timeline'),
  Maps: () => import('./pages/Maps'),
  AssetGallery: () => import('./pages/AssetGallery'),
  MapDetail: () => import('./pages/MapDetail'),
  NameGenerator: () => import('./pages/NameGenerator'),
  CustomEntities: () => import('./pages/CustomEntities'),
  DndTools: () => import('./pages/DndTools'),
  More: () => import('./pages/More'),
};
const HEAVY_PAGES = ['DndTools', 'MapDetail', 'NameGenerator'];

const Dashboard      = lazy(pageLoaders.Dashboard);
const Characters     = lazy(pageLoaders.Characters);
const Locations      = lazy(pageLoaders.Locations);
const Things         = lazy(pageLoaders.Things);
const Notes          = lazy(pageLoaders.Notes);
const Lore           = lazy(pageLoaders.Lore);
const Factions       = lazy(pageLoaders.Factions);
const Creatures      = lazy(pageLoaders.Creatures);
const Races          = lazy(pageLoaders.Races);
const Stories        = lazy(pageLoaders.Stories);
const StoryEditor    = lazy(pageLoaders.StoryEditor);
const BookDetail     = lazy(pageLoaders.BookDetail);
const EntityWiki     = lazy(pageLoaders.EntityWiki);
const Settings       = lazy(pageLoaders.Settings);
const Trash          = lazy(pageLoaders.Trash);
const Timeline       = lazy(pageLoaders.Timeline);
const Maps           = lazy(pageLoaders.Maps);
const AssetGallery   = lazy(pageLoaders.AssetGallery);
const MapDetail      = lazy(pageLoaders.MapDetail);
const NameGenerator  = lazy(pageLoaders.NameGenerator);
const CustomEntities = lazy(pageLoaders.CustomEntities);
const DndTools       = lazy(pageLoaders.DndTools);
const More           = lazy(pageLoaders.More);

function prefetchPages() {
  const order = Object.keys(pageLoaders).sort((a, b) => HEAVY_PAGES.includes(a) - HEAVY_PAGES.includes(b));
  const idle = window.requestIdleCallback || ((cb) => setTimeout(cb, 200));
  const next = () => {
    const name = order.shift();
    if (!name) return;
    pageLoaders[name]().catch(() => {}).finally(() => idle(next));
  };
  idle(next);
}

function PageLoader() {
  return (
    <div className="flex-1 flex items-center justify-center text-muted-foreground text-sm">
      Loading…
    </div>
  );
}

function App() {
  const { theme, fontSize, density } = useAppSettings();
  useEffect(() => { applyAppSettings({ theme, fontSize, density }); }, [theme, fontSize, density]);

  return (
    <Router>
      <Shell />
    </Router>
  );
}

function Shell() {
  const initialize    = useWorldStore(state => state.initialize);

  const [showOnboarding, setShowOnboarding] = useState(false);
  const [worldsPath, setWorldsPath]         = useState('');

  const pageRef   = useRef(null);
  const scrollRef = useRef(null);
  useRouteTransitions(pageRef, scrollRef);
  useEdgeSwipeBack(pageRef);

  useEffect(() => { initialize(); }, [initialize]);

  // Warm the other pages' code once the first screen is up.
  useEffect(() => {
    const t = setTimeout(prefetchPages, 1500);
    return () => clearTimeout(t);
  }, []);

  useEffect(() => {
    api.getInfo().then(({ firstLaunch, worldsPath: wp }) => {
      setWorldsPath(wp || '');
      if (firstLaunch) setShowOnboarding(true);
    }).catch(() => {});
  }, []);

  return (
    <div className="flex h-full w-full flex-col overflow-hidden bg-background text-foreground">
      <AppChrome>
        <main ref={pageRef} className="app-safe-area flex-1 flex flex-col overflow-hidden relative bg-background">
          <div id="app-scroll" ref={scrollRef} className="app-scroll flex-1 flex flex-col overflow-y-auto relative mobile-bottom-pad">
            <ErrorBoundary>
            <Suspense fallback={<PageLoader />}>
              <Routes>
                <Route path="/" element={<Dashboard />} />
                <Route path="/characters" element={<Characters />} />
                <Route path="/characters/:id" element={<EntityWiki />} />
                <Route path="/locations" element={<Locations />} />
                <Route path="/locations/:id" element={<EntityWiki />} />
                <Route path="/things" element={<Things />} />
                <Route path="/things/:id" element={<EntityWiki />} />
                <Route path="/lore" element={<Lore />} />
                <Route path="/lore/:id" element={<EntityWiki />} />
                <Route path="/notes" element={<Notes />} />
                <Route path="/notes/:id" element={<EntityWiki />} />
                <Route path="/factions" element={<Factions />} />
                <Route path="/factions/:id" element={<EntityWiki />} />
                <Route path="/creatures" element={<Creatures />} />
                <Route path="/creatures/:id" element={<EntityWiki />} />
                <Route path="/races" element={<Races />} />
                <Route path="/races/:id" element={<EntityWiki />} />
                <Route path="/stories" element={<Stories />} />
                <Route path="/stories/:id" element={<StoryEditor />} />
                <Route path="/books/:bookId" element={<BookDetail />} />
                <Route path="/timeline" element={<Timeline />} />
                <Route path="/maps" element={<Maps />} />
                <Route path="/maps/:id" element={<MapDetail />} />
                <Route path="/assets" element={<AssetGallery />} />
                <Route path="/names" element={<NameGenerator />} />
                <Route path="/custom/:typeId" element={<CustomEntities />} />
                <Route path="/custom/:typeId/:id" element={<EntityWiki />} />
                <Route path="/settings" element={<Settings />} />
                <Route path="/trash" element={<Trash />} />
                <Route path="/tools/*" element={<DndTools />} />
                <Route path="/more" element={<More />} />
              </Routes>
            </Suspense>
            </ErrorBoundary>
          </div>
        </main>
      </AppChrome>
      <BottomNav />
      <SaveBanner />
      <PagesWatcher />
      {showOnboarding && (
        <OnboardingModal worldsPath={worldsPath} onClose={() => setShowOnboarding(false)} />
      )}
    </div>
  );
}

export default App;
