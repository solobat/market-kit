import json
import tempfile
import unittest
from pathlib import Path
from security_metadata import variational_name_hints, variational_pair_gaps


class VariationalNameHintsTests(unittest.TestCase):
    def test_names_distinguish_etf_index_commodity_and_crypto_without_ratios(self):
        rows = [('ZEC', 'Zcash'), ('ZCSH', 'Grayscale Zcash ETF'),
                ('US100S', 'Swap on US Non-Financial 100'),
                ('USOILP', 'Swap on WTI Crude Oil'), ('AGLD', 'Adventure Gold'),
                ('TZA', 'Direxion Daily Small Cap Bear 3X ETF')]
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / 'stats.json'
            path.write_text(json.dumps({'listings': [dict(ticker=t, name=n) for t, n in rows]}))
            hints = variational_name_hints(path)
        self.assertIsNone(hints['ZEC']['kind'])
        self.assertIsNone(hints['AGLD']['kind'])
        self.assertEqual(hints['ZCSH']['kind'], 'stock')
        self.assertEqual(hints['US100S']['kind'], 'index')
        self.assertEqual(hints['USOILP']['kind'], 'commodity')
        self.assertEqual(hints['TZA']['kind'], 'stock')
        self.assertNotIn('multiplier', hints['TZA'])


    def test_resolved_but_ambiguous_perpetual_blocks_primary_even_with_fallback(self):
        def row(venue, ticker, uid, status='eligible', kind='perpetual'):
            return dict(key=[venue, ticker, kind], result=dict(status='resolved', market=dict(
                underlyingId=uid, comparisonStatus=status, assetClass=uid.split(':')[0],
                comparisonKey=uid + ('/USDC' if venue == 'variational' else '/USDT'))))
        var = row('variational', 'O', 'crypto:o')
        fallback = row('binance', 'OUSDT', 'crypto:o')
        equity = row('bitget', 'ROUSDT', 'equity:o', kind='spot')
        self.assertFalse(variational_pair_gaps([var, fallback, equity]))
        for primary in [row('bybit', 'OUSDT', 'unknown:o', 'ambiguous'),
                        row('bybit', 'OUSDT', 'equity:o')]:
            gaps = variational_pair_gaps([var, primary, fallback, equity])
            self.assertEqual(gaps[tuple(var['key'])]['counterpart'], primary['key'])
        blocked = row('variational', 'O', 'unknown:o', 'ambiguous')
        self.assertTrue(variational_pair_gaps([blocked, fallback]))
        self.assertFalse(variational_pair_gaps([var, row('bybit', 'OUSDT', 'crypto:o')]))

    def test_explicit_stock_is_separate_and_missing_crypto_response_is_visible(self):
        var = dict(key=['variational', 'XYZ', 'perpetual'],
                   result=dict(market=dict(assetClass='rwa_stock')))
        bybit = dict(key=['bybit', 'XYZUSDT', 'perpetual'], result=None)
        self.assertFalse(variational_pair_gaps([var, bybit]))
        var['result']['market'].update(assetClass='crypto', comparisonStatus='eligible',
                                       underlyingId='crypto:xyz', comparisonKey='crypto:xyz/USDC')
        gap = variational_pair_gaps([var, bybit])[tuple(var['key'])]
        self.assertEqual(gap['blocked'], ['bybit'])
