import { addCollection, setCustomIconLoader } from "@vben-core/icons";

import antDesign from "@iconify/json/json/ant-design.json";
import bx from "@iconify/json/json/bx.json";
import carbon from "@iconify/json/json/carbon.json";
import ep from "@iconify/json/json/ep.json";
import fluentMdl2 from "@iconify/json/json/fluent-mdl2.json";
import ion from "@iconify/json/json/ion.json";
import lucide from "@iconify/json/json/lucide.json";
import mdi from "@iconify/json/json/mdi.json";

type IconifyCollection = Parameters<typeof addCollection>[0];
type IconifyAliases = NonNullable<IconifyCollection["aliases"]>;

function pickIcons(collection: IconifyCollection, iconNames: string[]): IconifyCollection {
  const icons: IconifyCollection["icons"] = {};
  const aliases: IconifyAliases = {};
  const pending = [...iconNames];
  const visited = new Set<string>();

  while (pending.length > 0) {
    const iconName = pending.shift();
    if (!iconName || visited.has(iconName)) {
      continue;
    }
    visited.add(iconName);

    const icon = collection.icons[iconName];
    if (icon) {
      icons[iconName] = icon;
      continue;
    }

    const alias = collection.aliases?.[iconName];
    if (alias) {
      aliases[iconName] = alias;
      pending.push(alias.parent);
    }
  }

  const pickedCollection: IconifyCollection = {
    ...collection,
    icons,
  };
  if (Object.keys(aliases).length > 0) {
    pickedCollection.aliases = aliases;
  } else {
    delete pickedCollection.aliases;
  }
  return pickedCollection;
}

const localCollections = {
  "ant-design": pickIcons(antDesign, ["upload-outlined"]),
  bx: pickIcons(bx, ["bxl-react"]),
  carbon: pickIcons(carbon, ["logo-github", "workspace"]),
  ep: pickIcons(ep, ["expand", "fold"]),
  "fluent-mdl2": pickIcons(fluentMdl2, ["world-clock"]),
  ion: pickIcons(ion, [
    "bar-chart-outline",
    "grid-outline",
    "home-outline",
    "key-outline",
    "layers-outline",
    "logo-angular",
    "logo-html5",
    "logo-javascript",
    "logo-vue",
    "settings-outline",
  ]),
  lucide,
  mdi: pickIcons(mdi, ["home-outline", "keyboard-esc"]),
} satisfies Record<string, IconifyCollection>;

let registered = false;

function getLocalCollection(prefix: string) {
  return localCollections[prefix as keyof typeof localCollections];
}

function registerOfflineIconCollections() {
  if (registered) {
    return;
  }

  Object.values(localCollections).forEach((collection) => {
    addCollection(collection);
    setCustomIconLoader(() => null, collection.prefix);
  });
  registered = true;
}

function hasOfflineIconCollection(prefix: string) {
  return Boolean(getLocalCollection(prefix));
}

function getOfflineIconNames(prefix: string) {
  const collection = getLocalCollection(prefix);
  if (!collection) {
    return [];
  }

  return Object.keys(collection.icons).map((iconName) => `${collection.prefix}:${iconName}`);
}

export { getOfflineIconNames, hasOfflineIconCollection, registerOfflineIconCollections };
