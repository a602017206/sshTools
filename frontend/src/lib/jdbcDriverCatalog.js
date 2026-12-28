import { categoryLabel } from './databaseTypeCatalog.js';
import { jdbcProducts } from './jdbcProducts.js';

export function filterDrivers(drivers, search, status, category) {
  const keyword = search.trim().toLowerCase();
  return drivers.filter(driver => {
    const group = (driver.category || 'relational').toLowerCase();
    if (category !== 'all' && group !== category) return false;
    if (status !== 'all' && Boolean(driver.installed) !== (status === 'installed')) return false;
    if (!keyword) return true;
    const aliases = jdbcProducts.filter(p => p.driver === driver.id).map(p => p.label);
    const versions = (driver.profiles || []).map(profile => profile.version);
    return [driver.name, driver.id, group, categoryLabel(group), driver.recommendedVersion, ...aliases, ...versions]
      .some(item => item?.toLowerCase().includes(keyword));
  });
}

export function visibleDriver(filtered, id) {
  return filtered.find(driver => driver.id === id) ?? filtered[0] ?? null;
}
