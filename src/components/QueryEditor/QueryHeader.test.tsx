import { isAssistantAvailable, QueryWithAssistantButton } from '@grafana/assistant';
import { CoreApp } from '@grafana/data';
import { config } from '@grafana/runtime';
import { act, render, screen, waitFor } from '@testing-library/react';
import React from 'react';
import { QueryHeader } from './QueryHeader';
import { openMenu } from 'react-select-event';

import { mockDatasource, mockQuery } from '../__fixtures__/Datasource';
import { AsyncState } from 'react-use/lib/useAsyncFn';
import { defaultQuery } from 'types';
import { DatabaseItem } from 'response_parser';

jest.mock('@grafana/runtime', () => {
  const original = jest.requireActual('@grafana/runtime');
  return {
    ...original,
    getTemplateSrv: () => ({
      getVariables: () => [],
      replace: (s: string) => s,
    }),
    reportInteraction: (string, props) => ({}),
    config: {
      ...original.config,
      buildInfo: {
        ...original.config.buildInfo,
        version: '8.5.0',
      },
    },
  };
});

jest.mock('@grafana/assistant', () => ({
  isAssistantAvailable: jest.fn(),
  QueryWithAssistantButton: jest.fn(() => 'Query with Assistant'),
}));

const unsubscribe = jest.fn();
const mockAvailability = (available: boolean) =>
  jest.mocked(isAssistantAvailable).mockReturnValue({
    subscribe: (next: (value: boolean) => void) => {
      next(available);
      return { unsubscribe };
    },
  } as unknown as ReturnType<typeof isAssistantAvailable>);

const defaultProps = {
  onChange: jest.fn(),
  datasource: mockDatasource(),
  query: mockQuery,
  dirty: false,
  setDirty: jest.fn(),
  onRunQuery: jest.fn(),
  templateVariableOptions: [],
};

describe('QueryEditor', () => {
  describe('it is loading the databases', () => {
    it('should render a loading message', async () => {
      const databases: AsyncState<DatabaseItem[]> = { loading: true };
      await waitFor(() => render(<QueryHeader {...defaultProps} databases={databases} />));
      await waitFor(() => screen.getByTestId('Spinner'));
    });
  });
  const databases: AsyncState<DatabaseItem[]> = {
    loading: false,
    value: [
      { text: 'foo', value: 'foo' },
      { text: 'bar', value: 'bar' },
    ],
  };

  describe('when there are databases', () => {
    it('should select a format by default', async () => {
      const onChange = jest.fn();
      await waitFor(() => render(<QueryHeader {...defaultProps} databases={databases} onChange={onChange} />));
      await waitFor(() => screen.getByText('foo'));
      expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ resultFormat: 'table' }));
    });

    it('should select a database by default', async () => {
      const onChange = jest.fn();
      await waitFor(() => render(<QueryHeader {...defaultProps} databases={databases} onChange={onChange} />));
      await waitFor(() => screen.getByText('foo'));
      expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ database: 'foo' }));
    });

    it('should render with the default database selected', async () => {
      const ds = mockDatasource();
      ds.getDefaultOrFirstDatabase = jest.fn().mockResolvedValue('bar');
      await waitFor(() => render(<QueryHeader {...defaultProps} databases={databases} datasource={ds} />));
      await waitFor(() => screen.getByText('bar'));
    });

    it('should select a database', async () => {
      const onChange = jest.fn();
      await waitFor(async () => {
        render(<QueryHeader {...defaultProps} databases={databases} onChange={onChange} />);

        await screen.getByText('foo');
        const sel = await screen.getByLabelText('Database:');
        act(() => openMenu(sel));
        (await screen.getByText('bar')).click();
      });
      expect(onChange).toHaveBeenCalledWith(
        expect.objectContaining({ database: 'bar', expression: defaultQuery.expression })
      );
    });

    it('should show a warning if switching from raw mode', async () => {
      const onChange = jest.fn();
      const setDirty = jest.fn();
      await waitFor(() =>
        render(
          <QueryHeader
            {...defaultProps}
            query={{
              ...mockQuery,
              rawMode: true,
            }}
            databases={databases}
            onChange={onChange}
            dirty={true}
            setDirty={setDirty}
          />
        )
      );
      await waitFor(async () => {
        (await screen.getByLabelText('Builder')).click();
        await screen.getByText('Are you sure?');
        (await screen.getByText('Confirm')).click();
      });
      expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ rawMode: false }));
      expect(setDirty).toHaveBeenCalledWith(false);
    });

    it('runs a query', async () => {
      const onRunQuery = jest.fn();
      await waitFor(async () => {
        render(<QueryHeader {...defaultProps} databases={databases} onRunQuery={onRunQuery} />);
        screen.getByText('foo');
        (await screen.getByText('Run query')).click();
      });
      expect(onRunQuery).toHaveBeenCalledTimes(1);
    });

    it('should reset database when cluster changes', async () => {
      const onChange = jest.fn();
      const ds = mockDatasource();
      ds.getClusters = jest.fn().mockResolvedValue([
        { name: 'cluster-a', uri: 'https://cluster-a.kusto.windows.net' },
        { name: 'cluster-b', uri: 'https://cluster-b.kusto.windows.net' },
      ]);
      const query = { ...mockQuery, database: 'foo', clusterUri: 'https://cluster-a.kusto.windows.net' };
      await waitFor(async () => {
        render(<QueryHeader {...defaultProps} datasource={ds} query={query} databases={databases} onChange={onChange} />);
        await screen.getByText('foo');
        const sel = screen.getByLabelText('Cluster:');
        act(() => openMenu(sel));
        screen.getByText('cluster-b').click();
      });
      expect(onChange).toHaveBeenCalledWith(
        expect.objectContaining({ clusterUri: 'https://cluster-b.kusto.windows.net', database: '', expression: defaultQuery.expression })
      );
    });
  });

  describe('format selector', () => {
    it('should select a format', async () => {
      const onChange = jest.fn();
      await waitFor(async () => {
        render(<QueryHeader {...defaultProps} onChange={onChange} databases={databases} />);
        const sel = await screen.getByLabelText('Format as:');
        act(() => openMenu(sel));
        (await screen.getByText('Time series')).click();
      });
      expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ resultFormat: 'time_series' }));
    });

    it('should select handle ADX time series format', async () => {
      const onChange = jest.fn();
      let query = { ...defaultProps.query, rawMode: true };
      const { rerender } = render(
        <QueryHeader {...defaultProps} onChange={onChange} query={query} databases={databases} />
      );
      await waitFor(async () => {
        const sel = await screen.getByLabelText('Format as:');
        act(() => openMenu(sel));
        (await screen.getByText('ADX Time series')).click();
      });
      expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ resultFormat: 'time_series_adx_series' }));
      // simulate change of mode
      query = { ...defaultProps.query, rawMode: false, resultFormat: 'time_series_adx_series' };
      await waitFor(() =>
        rerender(<QueryHeader {...defaultProps} onChange={onChange} query={query} databases={databases} />)
      );
      // it should change to time_series since it's using the visual editor
      expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ resultFormat: 'time_series' }));
    });
  });

  describe('kql explanation', () => {
    it('renders the Explain KQL button in raw mode', async () => {
      const onChange = jest.fn();
      await waitFor(() =>
        render(
          <QueryHeader
            {...defaultProps}
            query={{
              ...mockQuery,
              rawMode: true,
            }}
            onChange={onChange}
            databases={databases}
          />
        )
      );
      expect(screen.getByText('Explain KQL')).toBeInTheDocument();
    });
  });

  describe('Query with Assistant', () => {
    const rawQuery = { ...mockQuery, rawMode: true };

    beforeEach(() => {
      config.featureToggles.queryWithAssistant = true;
      mockAvailability(true);
    });

    afterEach(() => {
      config.featureToggles.queryWithAssistant = false;
      jest.clearAllMocks();
    });

    it.each([CoreApp.Explore, CoreApp.Dashboard, CoreApp.PanelEditor])(
      'shows the Assistant button in %s',
      async (app) => {
        render(<QueryHeader {...defaultProps} databases={databases} app={app} />);
        expect(await screen.findByText('Query with Assistant')).toBeInTheDocument();
        expect(jest.mocked(QueryWithAssistantButton).mock.calls[0][0]).toMatchObject({
          currentQuery: mockQuery,
          queries: [mockQuery],
          app,
          datasourceApi: null,
        });
      }
    );

    it.each([CoreApp.UnifiedAlerting, undefined])('keeps the LLM features when the app is %s', async (app) => {
      render(<QueryHeader {...defaultProps} query={rawQuery} databases={databases} app={app} />);
      expect(await screen.findByText('Explain KQL')).toBeInTheDocument();
      expect(screen.getByLabelText('OpenAI')).toBeInTheDocument();
      expect(screen.queryByText('Query with Assistant')).not.toBeInTheDocument();
    });

    it('keeps the LLM features when the Assistant is not available', async () => {
      mockAvailability(false);
      render(<QueryHeader {...defaultProps} query={rawQuery} databases={databases} app={CoreApp.Explore} />);
      expect(await screen.findByText('Explain KQL')).toBeInTheDocument();
      expect(screen.getByLabelText('OpenAI')).toBeInTheDocument();
      expect(screen.queryByText('Query with Assistant')).not.toBeInTheDocument();
    });

    it('does not check the Assistant when the feature toggle is off', async () => {
      config.featureToggles.queryWithAssistant = false;
      render(<QueryHeader {...defaultProps} databases={databases} app={CoreApp.Explore} />);
      await screen.findByText('foo');
      expect(isAssistantAvailable).not.toHaveBeenCalled();
      expect(screen.queryByText('Query with Assistant')).not.toBeInTheDocument();
    });

    it('closes the availability subscription on unmount', async () => {
      const { unmount } = render(<QueryHeader {...defaultProps} databases={databases} app={CoreApp.Explore} />);
      await screen.findByText('Query with Assistant');
      unmount();
      expect(unsubscribe).toHaveBeenCalled();
    });

    it('hides the OpenAI mode and Explain KQL when the Assistant is enabled', async () => {
      render(<QueryHeader {...defaultProps} query={rawQuery} databases={databases} app={CoreApp.Explore} />);
      await screen.findByText('Query with Assistant');
      expect(screen.queryByText('Explain KQL')).not.toBeInTheDocument();
      expect(screen.queryByLabelText('OpenAI')).not.toBeInTheDocument();
      expect(screen.getByLabelText('KQL')).toBeInTheDocument();
    });

    it('moves a saved OpenAI query to KQL mode when the Assistant is enabled', async () => {
      const onChange = jest.fn();
      const query = { ...mockQuery, rawMode: false, OpenAI: true, query: 'StormEvents | take 10' };
      render(
        <QueryHeader {...defaultProps} query={query} onChange={onChange} databases={databases} app={CoreApp.Explore} />
      );
      await waitFor(() =>
        expect(onChange).toHaveBeenCalledWith(
          expect.objectContaining({ rawMode: true, OpenAI: false, query: 'StormEvents | take 10' })
        )
      );
    });

    it.each([
      ['Builder', { rawMode: false, OpenAI: false }],
      ['KQL', { rawMode: true, OpenAI: false }],
    ])('keeps a %s query in its mode when the Assistant is enabled', async (_, mode) => {
      const onChange = jest.fn();
      render(
        <QueryHeader
          {...defaultProps}
          query={{ ...mockQuery, ...mode }}
          onChange={onChange}
          databases={databases}
          app={CoreApp.Explore}
        />
      );
      await screen.findByText('Query with Assistant');
      expect(onChange).not.toHaveBeenCalledWith(expect.objectContaining({ rawMode: !mode.rawMode }));
      expect(onChange).not.toHaveBeenCalledWith(expect.objectContaining({ OpenAI: true }));
    });

    it('keeps a saved OpenAI query in OpenAI mode outside the app gate', async () => {
      const onChange = jest.fn();
      const query = { ...mockQuery, rawMode: false, OpenAI: true };
      render(
        <QueryHeader
          {...defaultProps}
          query={query}
          onChange={onChange}
          databases={databases}
          app={CoreApp.UnifiedAlerting}
        />
      );
      await screen.findByText('foo');
      expect(onChange).not.toHaveBeenCalledWith(expect.objectContaining({ OpenAI: false }));
    });
  });
});
