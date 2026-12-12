import { experiment } from './experiment';
self.onmessage = (e) => {
  try {
    self.postMessage({ report: experiment(e.data.cfg, e.data.ds) });
  } catch (err) {
    self.postMessage({ error: (err as Error).message });
  }
};
