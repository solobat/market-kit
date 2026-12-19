"""Read-only security metadata drift checks; changes are review leads, not rebases."""
import json
from pathlib import Path

FIELDS = ('isin', 'baseCoin', 'quoteCoin', 'symbolType', 'isReality', 'fullName', 'status')


def read_catalog(path):
    payload = json.loads(Path(path).read_text())
    rows = payload.get('data') if isinstance(payload, dict) else payload
    if not isinstance(rows, list):
        raise ValueError('official security catalog must contain a data list')
    by_symbol = {}
    for row in rows:
        symbol = str(row.get('symbol', '')).strip().upper()
        if not symbol or symbol in by_symbol:
            raise ValueError('missing or duplicate official security symbol: ' + symbol)
        by_symbol[symbol] = row
    return by_symbol


def compare_catalogs(current, previous):
    changes = {}
    for symbol in sorted(current.keys() & previous.keys()):
        before, after = previous[symbol], current[symbol]
        deltas = []
        for field in FIELDS:
            old, new = before.get(field) or '', after.get(field) or ''
            if str(old).strip().casefold() == str(new).strip().casefold():
                continue
            if field == 'isin':
                kind = ('security_identifier_changed' if old and new else
                        'security_identifier_enriched' if new else 'security_identifier_missing')
            elif field == 'status':
                kind = 'trading_status_changed'
            else:
                kind = 'security_metadata_changed'
            deltas.append({'field': field, 'kind': kind, 'before': old, 'after': new})
        if deltas:
            changes[symbol] = deltas
    return {'changes': changes, 'addedSymbols': sorted(current.keys() - previous.keys()),
            'absentSymbols': sorted(previous.keys() - current.keys()),
            'note': 'Catalog changes do not prove a split, conversion ratio, delisting, or external price equivalence.'}


def extended_categories(path):
    """Index only official perpetual names and their base/quote display variant."""
    rows = json.loads(Path(path).read_text())['data']
    result = {}
    for row in rows:
        if row.get('type') != 'PERPETUAL':
            continue
        category = {'Equity': 'rwa_stock', 'ETF/Index': 'rwa_stock',
                    'Commodity': 'rwa_commodity'}.get(row.get('subCategory'))
        if category is None and row.get('category') == 'RWA' and row.get('subCategory') == 'Pre-market':
            category = 'rwa_stock'
        if category is None and row.get('category') == 'Crypto':
            category = 'crypto'
        if category:
            for symbol in [row['name'], row['assetName'] + '/' + row['collateralAssetName']]:
                if symbol in result and result[symbol] != category:
                    raise ValueError('conflicting official Extended category: ' + symbol)
                result[symbol] = category
    return result


def variational_name_hints(path):
    """Conservative name-based review leads, never trading identities or unit ratios."""
    import re
    rows = json.loads(Path(path).read_text())['listings']
    result = {}
    companies = {'CVNA': 'Carvana Co.', 'JPM': 'JPMorgan Chase & Co.',
                 'BSP': 'Bending Spoons S.p.A.', 'NOK': 'Nokia Oyj', 'NVO': 'Novo Nordisk A/S'}
    commodities = {'Swap on Brent Crude Oil', 'Swap on Cocoa', 'Swap on Gold Spot',
                   'Swap on Silver Spot', 'Swap on WTI Crude Oil', 'Swap on Copper Spot',
                   'Swap on Heating Oil', 'Swap on Gasoline', 'Copper'}
    indices = {'Swap on US Non-Financial 100', 'Swap on China Index', 'Swap on US 500',
               'Swap on Dollar Index', 'Swap on FANG+ Index', 'Swap on Taiwan Index',
               'Swap on US2K Spot', 'Swap on Volatility Index', 'Swap on US30 Spot',
               'Swap on US MidCap Spot'}
    for row in rows:
        symbol, name = row['ticker'], row['name']
        if not symbol or symbol in result:
            raise ValueError('missing/duplicate Variational ticker: ' + symbol)
        kind = None
        if name in commodities:
            kind = 'commodity'
        elif name in indices:
            kind = 'index'
        elif companies.get(symbol) == name or re.search(r'\b(Inc\.?|Corp\.?|Corporation|Holdings|ETF|PLC|Ltd\.?|Limited|Company|Incorporated)\b', name, re.I):
            kind = 'stock'
        result[symbol] = {'name': name, 'kind': kind,
                          'note': 'Name is a review lead; no issuer address, share class, ratio or cross-venue comparability inferred.'}
    return result


def native_market_statuses(aster_path=None, lighter_path=None, binance_path=None, popdex_path=None):
    """Native status evidence only; never map aliases or infer delisting history."""
    result = {}
    if aster_path:
        for row in json.loads(Path(aster_path).read_text())['symbols']:
            if row.get('contractType') == 'PERPETUAL':
                result[('aster', row['symbol'], 'perpetual')] = {
                    'status': row.get('status'), 'inactive': row.get('status') == 'SETTLING'}
    if lighter_path:
        for row in json.loads(Path(lighter_path).read_text())['order_books']:
            if row.get('market_type') in ('perp', 'spot'):
                kind = 'perpetual' if row['market_type'] == 'perp' else 'spot'
                result[('lighter', row['symbol'], kind)] = {
                    'status': row.get('status'), 'marketId': row.get('market_id'),
                    'marketDeployer': row.get('market_deployer'),
                    'inactive': row.get('status') == 'inactive'}
    if binance_path:
        for row in json.loads(Path(binance_path).read_text())['symbols']:
            if row.get('contractType') in ('PERPETUAL', 'TRADIFI_PERPETUAL'):
                result[('binance', row['symbol'], 'perpetual')] = {
                    'status': row.get('status'), 'contractType': row['contractType'],
                    'settlementAsset': row.get('marginAsset'),
                    'inactive': row.get('status') in ('PRE_TRADING', 'PENDING_TRADING', 'SETTLING')}
            kind = row.get('contractType', '').removesuffix('_DELIVERING')
            if kind not in ('CURRENT_QUARTER', 'NEXT_QUARTER'):
                continue
            for market_type in ('perpetual', 'future'):
                result[('binance', row['symbol'], market_type)] = {
                    'quarterlyFuture': True, 'contractType': row['contractType'],
                    'expiryAtMs': row.get('deliveryDate'),
                    'settlementAsset': row.get('marginAsset'),
                    'quoteAsset': row.get('quoteAsset'), 'baseAsset': row.get('baseAsset')}
    if popdex_path:
        for row in json.loads(Path(popdex_path).read_text())['data']:
            if row.get('category') == 'Futures':
                result[('popdex', row['symbol'], 'perpetual')] = {
                    'status': row.get('status'), 'assetClass': row.get('assetClass'),
                    'settlementAsset': row.get('settlementToken'),
                    'inactive': row.get('status') in ('PreTrading', 'Delisted')}
    return result


def expired_contract_review(market, now_ms):
    """Review explicit expiry only; never parse dates out of display symbols."""
    try:
        expiry = int(market.get('expiryAtMs') or 0)
    except (TypeError, ValueError):
        return False
    return expiry > 0 and expiry <= now_ms and market.get('comparisonStatus') != 'prohibited'


def source_identity_conflicts(rows):
    """Missing native fields are evidence gaps, not contradictory identities."""
    aliases = {'stock': 'rwa_stock', 'equity': 'rwa_stock'}
    values = [set(), set(), set()]
    for row in rows:
        base = (row.get('baseAsset') or '').upper()
        quote = (row.get('quoteAsset') or '').upper()
        category = (row.get('assetClass') or row.get('assetClassHint') or '').lower()
        category = aliases.get(category, category)
        for bucket, value in zip(values, (base, quote, category)):
            if value and value not in ('unknown', 'unclassified'):
                bucket.add(value)
    return any(len(bucket) > 1 for bucket in values)


def variational_pair_gaps(rows):
    """Report blocked perpetual pairs even when both symbols resolve successfully.

    A shared ticker only selects candidates for review. Never infer equivalence
    or overwrite classifications from names, prices or tickers.
    """
    markets = {tuple(row['key']): (row.get('result') or {}).get('market') or {}
               for row in rows if row['key'][2] == 'perpetual'}
    gaps = {}
    for key, var in markets.items():
        venue, symbol, _ = key
        if venue != 'variational' or not symbol:
            continue
        # Explicit TradFi restrictions are reviewed separately, outside crypto coverage.
        if var.get('assetClass') not in (None, '', 'unknown', 'crypto'):
            continue
        for exchange in ('bybit', 'binance'):
            other_key = (exchange, symbol + 'USDT', 'perpetual')
            if other_key not in markets:
                continue
            other = markets[other_key]
            blocked = [k[0] for k, m in ((key, var), (other_key, other))
                       if m.get('comparisonStatus') != 'eligible' or not m.get('comparisonKey')
                       or not m.get('underlyingId') or m.get('assetClass') in (None, '', 'unknown')]
            if blocked or var.get('underlyingId') != other.get('underlyingId'):
                gaps[key] = dict(counterpart=list(other_key), blocked=blocked,
                                 underlyingIds=[var.get('underlyingId'), other.get('underlyingId')])
            break
    return gaps
